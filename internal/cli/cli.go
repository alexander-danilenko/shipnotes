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
	"os"
	"os/signal"
	"slices"
	"syscall"
	"time"

	"github.com/alexander-danilenko/shipnotes/internal/application"
	"github.com/alexander-danilenko/shipnotes/internal/domain/issue"
	"github.com/alexander-danilenko/shipnotes/internal/domain/notes"
	"github.com/alexander-danilenko/shipnotes/internal/domain/routing"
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

	return generate(ctx, console, service, application.Input{
		CommitHash: ref,
		OutputPath: options.outputPath(),
		JQL:        cfg.Jira.Filter.JQL,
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

	githubLinks := slices.Contains(cfg.Preprocessors, config.PreprocessorGithubLinks)

	repository, err := newResolver(repoDir).resolve(ctx, cfg.Github, cfg.Git, opts.ref, githubLinks)

	// Print before checking the error, so a warning that came before a fatal
	// error is still shown.
	printNotices(console, repository.notices)

	if err != nil {
		return nil, "", err
	}

	coords := notes.Coordinates{GithubBaseURL: repository.githubBaseURL}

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

	renderer, err := newRenderer(cfg, opts.format, version)
	if err != nil {
		return nil, "", err
	}

	service := application.New(
		git.New(repoDir, console, repository.shippedRef),
		notes.NewBuilder(provider, newGithubIndex(ctx, githubLinks, repoDir, repository.githubBaseURL), console, settings),
		renderer,
		fileoutput.New(),
		searcher,
		repoDir,
	)

	return service, repository.rangeStart, nil
}

// printNotices shows the resolver's notices in order: a warning with a warning
// sign, a note dimmed.
func printNotices(console *terminal.Console, notices []notice) {
	for _, notice := range notices {
		if notice.severity == noticeWarning {
			console.Warn("⚠️  " + notice.text)
		} else {
			console.Dim(notice.text)
		}
	}
}

// newRenderer returns the renderer --format picks: the JSON renderer, or the
// Markdown renderer that runs markdown.template on the JSON output.
//
//nolint:ireturn // reason: the caller needs the notes.Renderer port, not one of its two adapters.
func newRenderer(cfg config.Config, format, version string) (notes.Renderer, error) {
	jsonRenderer := jsonoutput.New(outputSchemaURL(version))
	if format != formatMarkdown {
		return jsonRenderer, nil
	}

	// The config passed gate 3, so its template parses; an error here means
	// the built-in template is broken.
	markdownRenderer, err := markdown.New(cfg.Markdown.Template, jsonRenderer)
	if err != nil {
		return nil, err
	}

	return markdownRenderer, nil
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
// config has already passed gate 3, so its routing conditions are built and
// its Jira regexes compile; an error here would mean validation missed one,
// and is returned rather than panicking.
func builderSettings(cfg config.Config) (notes.Settings, error) {
	var settings notes.Settings

	for _, group := range cfg.Groups {
		settings.Groups = append(settings.Groups, group.Name)
	}

	for _, configured := range cfg.Routing {
		settings.Rules = append(settings.Rules, ruleFrom(configured))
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

// ruleFrom turns one configured routing rule into a domain rule. The config
// already built its conditions; only the action kinds are mapped here.
func ruleFrom(configured config.Rule) routing.Rule {
	kinds := map[config.ActionKind]routing.ActionKind{
		config.ActionAddGroup: routing.AddGroup,
		config.ActionSkip:     routing.Skip,
		config.ActionBreak:    routing.Break,
	}

	rule := routing.Rule{When: configured.When}

	for _, action := range configured.Actions {
		rule.Actions = append(rule.Actions, routing.Action{Kind: kinds[action.Kind], Group: action.Group})
	}

	return rule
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
