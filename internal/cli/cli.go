// Package cli is the interface layer: the command-line driving adapter and the
// composition root. It parses arguments, loads the config, builds the concrete
// infrastructure adapters, wires them into the application service, runs the
// use case, and presents the result. It is the only place that imports every
// other layer.
package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"net/url"
	"os"
	"os/signal"
	"slices"
	"syscall"
	"time"

	"github.com/alexander-danilenko/shipnotes/internal/application"
	"github.com/alexander-danilenko/shipnotes/internal/domain/issue"
	"github.com/alexander-danilenko/shipnotes/internal/domain/notes"
	"github.com/alexander-danilenko/shipnotes/internal/domain/routing"
	"github.com/alexander-danilenko/shipnotes/internal/domain/routing/conditions"
	"github.com/alexander-danilenko/shipnotes/internal/infrastructure/config"
	"github.com/alexander-danilenko/shipnotes/internal/infrastructure/fileoutput"
	"github.com/alexander-danilenko/shipnotes/internal/infrastructure/git"
	"github.com/alexander-danilenko/shipnotes/internal/infrastructure/jira"
	"github.com/alexander-danilenko/shipnotes/internal/infrastructure/jsonoutput"
	"github.com/alexander-danilenko/shipnotes/internal/infrastructure/markdown"
	"github.com/alexander-danilenko/shipnotes/internal/infrastructure/terminal"
)

// Run is the program's real entry point: it returns a process exit code. The
// version string comes from main.version and is reported by --version. Keeping
// Run separate from main makes the program straightforward to test.
func Run(args []string, version string) int {
	console := terminal.New(os.Stdout)

	options, err := parseArgs(args)
	if err != nil {
		// -h/--help is not a failure: the help text has already been printed.
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}

		return usageError(console, err)
	}

	// --version short-circuits before any git or config work: print and exit.
	if options.showVersion {
		console.Plain("shipnotes " + version)

		return 0
	}

	repoDir, err := resolveRepoDir(options.repoDir)
	if err != nil {
		console.Failure("💥 " + err.Error())

		return 1
	}

	if options.init {
		return runInit(console, repoDir, options.template, version)
	}

	// From here on the run is under way, so the banner goes up first and the
	// resolution notes and warnings below it read as part of the run rather than
	// as stray output above the title.
	console.Header()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	cfg, err := loadConfig(console, options, repoDir)
	if err != nil {
		printConfigError(console, err)

		return 1
	}

	service, ref, err := buildService(ctx, console, cfg, options, repoDir, version)
	if err != nil {
		return usageError(console, err)
	}

	jql := ""
	if cfg.Jira.Enabled {
		jql = cfg.Jira.Filter.JQL
	}

	return generate(ctx, console, service, application.Input{
		CommitHash: ref,
		OutputPath: options.outputPath(),
		JQL:        jql,
	})
}

// runInit writes the named config template into the repository root and says
// what to do next. It never edits .gitignore (KTD12); it only prints the hint.
func runInit(console *terminal.Console, repoDir, template, version string) int {
	path, err := writeStarterConfig(repoDir, template, version)
	if err != nil {
		console.Failure("💥 " + err.Error())

		return 1
	}

	console.Success("✨ Wrote " + path)
	console.Dim("Add .shipnotes.local.yml to .gitignore: it is meant for your own secrets and overrides.")

	return 0
}

// usageError reports a bad argument the same way everywhere: the message, then
// the pointer to --help, then the failing exit code the caller returns.
func usageError(console *terminal.Console, err error) int {
	console.Failure("💥 " + err.Error())
	console.Dim("Run 'shipnotes --help' for usage.")

	return 1
}

// loadConfig reads the config files (gates 1 and 2), loads the env files, and
// applies the env and flag overrides (gate 3), in that order (R7): env
// overrides first, so a flag wins.
func loadConfig(console *terminal.Console, opts options, repoDir string) (config.Config, error) {
	files, err := config.LoadFiles(repoDir)
	if err != nil {
		return config.Config{}, err
	}

	if warning, ok := config.CommittedTokenWarning(files.Main); ok {
		console.Warn("⚠️  " + warning)
	}

	// env_files itself may be overridden, so the overrides are read twice:
	// once to find the env files, and again with the variables they set.
	if err := config.LoadEnvFiles(files, append(config.EnvOverrides(os.LookupEnv), opts.overrides...)); err != nil {
		return config.Config{}, err
	}

	overrides := append(config.EnvOverrides(os.LookupEnv), opts.overrides...)

	return config.Finalize(files, overrides)
}

// outputSchemaURL is the JSON Schema of the JSON output, pinned to the tag of
// the shipnotes version that writes it.
func outputSchemaURL(version string) string {
	return "https://raw.githubusercontent.com/alexander-danilenko/shipnotes/v" + version +
		"/schema/shipnotes-output.schema.json"
}

// buildService wires the concrete infrastructure adapters into the application
// service, and resolves the range start. This is the composition root: the one
// spot that knows which concrete implementation backs each port. The Jira
// client is built only when Jira is enabled (KTD7), so a Jira-off run never
// makes a network request.
func buildService(
	ctx context.Context, console *terminal.Console, cfg config.Config, opts options, repoDir, version string,
) (*application.Service, string, error) {
	settings, err := builderSettings(cfg)
	if err != nil {
		return nil, "", err
	}

	githubBaseURL, err := resolveGithubBaseURL(ctx, console, cfg.Github, settings.GithubLinks, repoDir)
	if err != nil {
		return nil, "", err
	}

	shippedRef, err := resolveShippedRef(ctx, console, cfg.Git.ShippedRef, repoDir)
	if err != nil {
		return nil, "", err
	}

	ref, err := resolveRangeStart(ctx, console, opts.ref, cfg.Git, repoDir)
	if err != nil {
		return nil, "", err
	}

	coords := notes.Coordinates{GithubBaseURL: githubBaseURL}

	// The provider and searcher stay untyped nil when Jira is off: a nil
	// *jira.Client stored in an interface would not compare equal to nil.
	var (
		provider issue.Provider
		searcher application.IssueSearcher
	)

	if cfg.Jira.Enabled {
		client := jira.New(cfg.Jira.BaseURL, cfg.Jira.Email, cfg.Jira.Token, console)
		provider, searcher = client, client
		coords.JiraBaseURL = cfg.Jira.BaseURL
	}

	settings.Coordinates = coords
	settings.GeneratedAt = time.Now()

	jsonRenderer := jsonoutput.New(outputSchemaURL(version))

	var renderer notes.Renderer = jsonRenderer
	if opts.format == formatMarkdown {
		// The config passed gate 3, so its template parses; an error here
		// means the built-in template is broken.
		markdownRenderer, err := markdown.New(cfg.Markdown.Template, jsonRenderer)
		if err != nil {
			return nil, "", err
		}

		renderer = markdownRenderer
	}

	service := application.New(
		git.New(repoDir, console, shippedRef),
		notes.NewBuilder(provider, newGithubIndex(ctx, settings.GithubLinks, repoDir, githubBaseURL), console, settings),
		renderer,
		fileoutput.New(),
		searcher,
		repoDir,
	)

	return service, ref, nil
}

// newGithubIndex returns the GitHub index the builder asks which pull requests
// and commits exist, or untyped nil when the github_markdown_links
// preprocessor is off, so a run without it asks the remote nothing more.
//
//nolint:ireturn // reason: an untyped nil is needed; a nil *git.GithubIndex in the interface would not equal nil.
func newGithubIndex(ctx context.Context, githubLinks bool, repoDir, baseURL string) notes.GithubIndex {
	if !githubLinks {
		return nil
	}

	return git.NewGithubIndex(repoDir, git.MatchingRemote(ctx, repoDir, baseURL), baseURL)
}

// builderSettings turns the validated config into the builder's settings. The
// config has already passed gate 3, so its regexes compile; an error here
// would mean validation missed one, and is returned rather than panicking.
func builderSettings(cfg config.Config) (notes.Settings, error) {
	settings := notes.Settings{GithubLinks: slices.Contains(cfg.Preprocessors, config.PreprocessorGithubLinks)}

	for _, group := range cfg.Groups {
		settings.Groups = append(settings.Groups, group.Name)
	}

	for i, configured := range cfg.Routing {
		rule, err := ruleFrom(configured)
		if err != nil {
			return notes.Settings{}, fmt.Errorf("routing[%d]: %w", i, err)
		}

		settings.Rules = append(settings.Rules, rule)
	}

	// With Jira off there are no tickets: a nil TicketSubject tells the builder so.
	if !cfg.Jira.Enabled {
		return settings, nil
	}

	var err error

	if settings.TicketSubject, err = routing.ParseRegex(cfg.Jira.CommitSubjectRegex); err != nil {
		return notes.Settings{}, err
	}

	if cfg.Jira.CommitBodyRegex != "" {
		if settings.TicketBody, err = routing.ParseRegex(cfg.Jira.CommitBodyRegex); err != nil {
			return notes.Settings{}, err
		}
	}

	settings.ReplaceTicketLinks = slices.Contains(cfg.Preprocessors, config.PreprocessorJiraLinks)

	for _, project := range cfg.Jira.Projects {
		settings.Projects = append(settings.Projects, notes.ProjectName{Key: project.Key, Title: project.Name})
	}

	return settings, nil
}

// ruleFrom compiles one configured routing rule into a domain rule.
func ruleFrom(configured config.Rule) (routing.Rule, error) {
	when, err := conditionFrom(configured.When)
	if err != nil {
		return routing.Rule{}, err
	}

	kinds := map[config.ActionKind]routing.ActionKind{
		config.ActionAddGroup: routing.AddGroup,
		config.ActionSkip:     routing.Skip,
		config.ActionBreak:    routing.Break,
	}

	rule := routing.Rule{When: when}

	for _, action := range configured.Actions {
		rule.Actions = append(rule.Actions, routing.Action{Kind: kinds[action.Kind], Group: action.Group})
	}

	return rule, nil
}

// conditionFrom builds one condition map: every condition in it must hold.
// The combinators nest maps; every other key comes from the conditions
// registry, so a new condition needs no change here.
func conditionFrom(configured config.Conditions) (routing.All, error) {
	all := make(routing.All, 0, len(configured))

	for _, condition := range configured {
		built, err := oneCondition(condition)
		if err != nil {
			return nil, err
		}

		all = append(all, built)
	}

	return all, nil
}

// oneCondition builds one key of a condition map.
//
//nolint:ireturn // reason: a condition is any of the combinators or a registry entry's own type.
func oneCondition(condition config.Condition) (routing.Condition, error) {
	switch condition.Key {
	case config.CombinatorAnd:
		groups, err := groupsFrom(condition.Groups)

		return routing.All(groups), err
	case config.CombinatorOr:
		groups, err := groupsFrom(condition.Groups)

		return routing.Any(groups), err
	case config.CombinatorNot:
		groups, err := groupsFrom(condition.Groups)

		return routing.Not{Of: routing.All(groups)}, err
	}

	definition, ok := conditions.Lookup(condition.Key)
	if !ok {
		return nil, fmt.Errorf("unknown condition %q", condition.Key)
	}

	if definition.Value == conditions.Bool {
		return definition.Bool(condition.Bool), nil
	}

	re, err := routing.ParseRegex(condition.Regex)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", condition.Key, err)
	}

	return definition.Regex(re), nil
}

// groupsFrom builds the nested condition maps of a combinator.
func groupsFrom(configured []config.Conditions) ([]routing.Condition, error) {
	groups := make([]routing.Condition, 0, len(configured))

	for _, group := range configured {
		built, err := conditionFrom(group)
		if err != nil {
			return nil, err
		}

		groups = append(groups, built)
	}

	return groups, nil
}

// resolveRangeStart picks where the range starts, in precedence order: the
// positional <ref>, then git.last_ref, then the newest tag on the remote that
// HEAD contains (R21). For a tag it returns the object hash, which works even
// when the tag was never fetched locally under its name.
func resolveRangeStart(
	ctx context.Context, console *terminal.Console, ref string, cfg config.Git, repoDir string,
) (string, error) {
	if ref != "" {
		return ref, nil
	}

	if cfg.LastRef != "" {
		return cfg.LastRef, nil
	}

	tag, hash, err := git.NewestReachableTag(ctx, repoDir, cfg.Remote)
	if err != nil {
		return "", err
	}

	console.Dim("Starting after the last release tag, " + tag + ".")

	return hash, nil
}

// resolveGithubBaseURL determines the GitHub web base URL used to build commit
// and pull-request links: github.repo when set, else the repository's git
// remote.
//
// An explicit value that cannot be parsed is a fatal error — the user named a
// specific repository and we should not silently ignore a typo. When nothing
// resolves, the GitHub repository is simply absent: the function warns and
// returns an empty string, and the notes are generated without GitHub links.
//
// The github_markdown_links preprocessor promises links to pages that exist
// on GitHub, so with it on, a missing repository or one not on github.com is
// fatal instead of a warning.
func resolveGithubBaseURL(
	ctx context.Context, console *terminal.Console, github config.Github, githubLinks bool, repoDir string,
) (string, error) {
	var baseURL string

	if github.Repo != "" {
		parsed, ok := git.ParseGithubSpec(github.Repo)
		if !ok {
			return "", fmt.Errorf(
				"could not parse github.repo %q: expected a URL, an SSH remote, or \"org/repo\"", github.Repo)
		}

		baseURL = parsed
	} else {
		baseURL = git.InferRemoteBaseURL(ctx, repoDir)
	}

	if githubLinks {
		const name = "the github_markdown_links preprocessor"

		if baseURL == "" {
			return "", fmt.Errorf(
				"%s needs a GitHub repository, but none was found via github.repo or the git remote", name)
		}

		if !onGitHub(baseURL) {
			return "", fmt.Errorf("%s needs a repository on github.com, but %s is not", name, baseURL)
		}

		return baseURL, nil
	}

	if baseURL == "" {
		console.Warn("⚠️  No GitHub repository found via github.repo or the git remote; " +
			"commit and pull-request links will be omitted.")

		return "", nil
	}

	warnIfNotGitHub(console, baseURL)

	return baseURL, nil
}

// onGitHub reports whether a repository base URL is hosted on github.com.
func onGitHub(baseURL string) bool {
	parsed, err := url.Parse(baseURL)

	return err == nil && parsed.Hostname() == "github.com"
}

// resolveShippedRef determines which ref holds already-released work:
// git.shipped_ref, else the repository's default branch.
//
// An explicit value that is not a usable ref name is fatal, for the same reason
// an unparseable github.repo is: the user named something specific and a typo
// should not be silently ignored. When nothing resolves the feature is simply
// unavailable — the function warns and returns an empty string, and the notes
// are generated without already-shipped detection.
func resolveShippedRef(
	ctx context.Context, console *terminal.Console, ref, repoDir string,
) (string, error) {
	if ref != "" {
		if !git.IsValidRefName(ref) {
			return "", fmt.Errorf(
				"could not use git.shipped_ref %q: expected a branch or tag name such as \"origin/main\"", ref)
		}

		console.Dim(fmt.Sprintf("Reading already-released work from %s.", ref))

		return ref, nil
	}

	ref = git.InferDefaultBranchRef(ctx, repoDir)
	if ref == "" {
		console.Warn("⚠️  No release branch found via git.shipped_ref or the git remote; " +
			"already-shipped detection is off.")

		return "", nil
	}

	// An inferred ref is a guess, and a wrong guess is silent: the scan simply
	// finds nothing and every already-released commit reads as new work. Say
	// which branch was picked so a repository whose releases go out from
	// somewhere other than its default branch is obvious rather than puzzling.
	console.Dim(fmt.Sprintf(
		"Reading already-released work from %s (the repository's default branch; set git.shipped_ref to change it).",
		ref))

	return ref, nil
}

// warnIfNotGitHub warns when the resolved repository is not hosted on github.com.
// The tool builds GitHub-style "/commit/" and "/pull/" link paths, so another
// host (GitLab, Bitbucket, a self-hosted GitHub Enterprise) may produce links
// that do not resolve. The notes are still generated either way.
func warnIfNotGitHub(console *terminal.Console, baseURL string) {
	parsed, err := url.Parse(baseURL)
	if err != nil || parsed.Hostname() == "github.com" {
		return
	}

	console.Warn(fmt.Sprintf(
		"⚠️  %s is not on github.com; commit and pull-request links use GitHub's URL format "+
			"and may not resolve for this host.", baseURL))
}

// generate runs the use case and presents the outcome, returning the process
// exit code.
func generate(
	ctx context.Context, console *terminal.Console, service *application.Service, input application.Input,
) int {
	result, err := service.Run(ctx, input)
	if err != nil {
		console.Failure("\n💥 Failed to generate release notes\n")
		console.Plain(err.Error())

		return 1
	}

	console.Success(fmt.Sprintf("\n✨ Generated release notes for %d commits", result.CommitCount))
	console.Dim("📄 Written to: " + result.OutputPath)

	return 0
}
