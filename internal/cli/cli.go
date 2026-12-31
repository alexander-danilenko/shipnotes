// Package cli is the interface layer: the command-line driving adapter and the
// composition root. It parses arguments, loads the config, has app.go build the
// concrete infrastructure adapters and wire them into the application service,
// runs the use case, and presents the result as messages and an exit code.
// `shipnotes render` takes a shorter path: it loads the config only for its
// template, then renders a saved JSON document. It is the only package that
// imports every other layer.
package cli

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/alexander-danilenko/shipnotes/internal/application"
	"github.com/alexander-danilenko/shipnotes/internal/domain/notes"
	"github.com/alexander-danilenko/shipnotes/internal/infrastructure/config"
	"github.com/alexander-danilenko/shipnotes/internal/infrastructure/terminal"
)

// Run is the program's real entry point: it returns a process exit code. The
// version string comes from main.version and is reported by --version. Keeping
// Run separate from main, with its output streams passed in, makes the program
// straightforward to test.
//
// stdout carries only what was asked for: the notes with -o -, --version and
// --help. Every message (the banner, progress, warnings and errors) goes to
// stderr, so the notes can be piped while the messages stay on the screen.
func Run(args []string, version string, stdout, stderr io.Writer) int {
	console := terminal.New(stderr)

	options, err := parseArgs(args)
	if err != nil {
		// -h/--help is not a failure: print the help and stop.
		if errors.Is(err, flag.ErrHelp) {
			fmt.Fprint(stdout, usageText)

			return exitOK
		}

		return usageError(console, err)
	}

	// --version short-circuits before any git or config work: print and exit.
	if options.showVersion {
		fmt.Fprintln(stdout, "shipnotes "+version)

		return exitOK
	}

	repoDir, err := resolveRepoDir(options.repoDir)
	if err != nil {
		console.Failure("💥 " + err.Error())

		return exitError
	}

	if options.init {
		return runInit(console, repoDir, options.template, version)
	}

	// From here on the run is under way, so the banner goes up first and the
	// resolution notes and warnings below it read as part of the run rather than
	// as stray output above the title.
	console.Header()

	if options.render {
		return runRender(console, stdout, options, repoDir, version)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	cfg, err := loadConfig(console, options, repoDir)
	if err != nil {
		printConfigError(console, err)

		return exitError
	}

	service, ref, err := newAppModule(ctx, console, stdout, cfg, options, repoDir, version)
	if err != nil {
		return usageError(console, err)
	}

	return generate(ctx, console, service, application.Input{
		CommitHash: ref,
		OutputPath: resolveRepoPath(repoDir, options.outputPath()),
		JQL:        cfg.Jira.Filter.JQL,
	})
}

// runInit writes the named config template into the repository root and says
// what to do next. It never edits .gitignore (KTD12); it only prints the hint.
func runInit(console *terminal.Console, repoDir, template, version string) int {
	path, err := writeStarterConfig(repoDir, template, version)
	if err != nil {
		console.Failure("💥 " + err.Error())

		return exitError
	}

	console.Success("✨ Wrote " + path)
	console.Dim("Add .shipnotes.local.yml to .gitignore: it is meant for your own secrets and overrides.")

	return exitOK
}

// runRender is `shipnotes render`: it renders a saved JSON document to
// Markdown with no git and no Jira calls, and returns the process exit code
// (0 on success, 1 on any error).
func runRender(console *terminal.Console, stdout io.Writer, opts options, repoDir, version string) int {
	templateText, err := renderTemplate(console, opts, repoDir)
	if err != nil {
		printConfigError(console, err)

		return exitError
	}

	service, err := newRenderModule(stdout, templateText, opts, version)
	if err != nil {
		return usageError(console, err)
	}

	location, err := service.Run(resolveRepoPath(repoDir, opts.input), resolveRepoPath(repoDir, opts.outputPath()))
	if err != nil {
		console.Failure("\n💥 Failed to render release notes\n")
		console.Plain(err.Error())

		return exitError
	}

	console.Success("\n✨ Rendered release notes")
	console.Dim("📄 Written to: " + location)

	return exitOK
}

// renderTemplate picks render's template: --template FILE, else
// markdown.template from the config. The config is loaded over the embedded
// default like a normal run, with all three gates, so with no config file the
// template is the built-in one, and with Jira enabled its credentials must be
// set even though render never calls Jira.
func renderTemplate(console *terminal.Console, opts options, repoDir string) (string, error) {
	cfg, err := loadConfig(console, opts, repoDir)
	if err != nil {
		return "", err
	}

	if opts.templateFile == "" {
		return cfg.Markdown.Template, nil
	}

	text, err := os.ReadFile(resolveRepoPath(repoDir, opts.templateFile))
	if err != nil {
		return "", fmt.Errorf("--template: %w", err)
	}

	// An empty template would write empty notes; the config gates reject an
	// empty markdown.template for the same reason.
	if len(text) == 0 {
		return "", fmt.Errorf("--template %s: the file is empty", opts.templateFile)
	}

	return string(text), nil
}

// resolveRepoPath turns a path from the command line (the -o output, or
// render's input or --template) into the path to use: "-" (standard output for -o, standard
// input for render) and absolute paths as they are, and a relative path inside
// the repository directory. So `shipnotes --format=json` followed by
// `shipnotes render SHIPNOTES.json` finds the same file whichever folder the
// commands run from.
func resolveRepoPath(repoDir, path string) string {
	if path == stdoutTarget || filepath.IsAbs(path) {
		return path
	}

	return filepath.Join(repoDir, path)
}

// usageError reports a bad argument the same way everywhere: the message, then
// the pointer to --help, then the failing exit code the caller returns.
func usageError(console *terminal.Console, err error) int {
	console.Failure("💥 " + err.Error())
	console.Dim("Run 'shipnotes --help' for usage.")

	return exitError
}

// loadConfig reads the config files over the embedded default (gates 1 and 2),
// notes when there is no .shipnotes.yml, loads the env files, and
// applies the env and flag overrides (gate 3), in that order (R7): env
// overrides first, so a flag wins.
func loadConfig(console *terminal.Console, opts options, repoDir string) (config.Config, error) {
	files, err := config.LoadFiles(repoDir)
	if err != nil {
		return config.Config{}, err
	}

	if files.Main == nil {
		console.Dim("No .shipnotes.yml found; using an empty config. Run 'shipnotes init <template>' to group commits.")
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
	return "https://raw.githubusercontent.com/alexander-danilenko/shipnotes/" + schemaRef(version) +
		"/schema/shipnotes-output.schema.json"
}

// DevVersion is the version of a build that is not a release tag: --version
// reports it, and the schema URLs point at master instead of a tag.
const DevVersion = "dev"

// majorVersion is the major number of a release version ("1" for "1.2.0"), or
// "" for a dev build, which render then lets read a document of any version.
func majorVersion(version string) string {
	if version == DevVersion {
		return ""
	}

	major, _, _ := strings.Cut(version, ".")

	return major
}

// schemaRef is the git ref a schema URL points at: the release tag of the
// version, or master for a dev build, which has no tag.
func schemaRef(version string) string {
	if version == DevVersion {
		return "master"
	}

	return "v" + version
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

// The process exit codes, part of the stable contract: CI tells a blocked
// release from a broken run by them.
const (
	exitOK         = 0
	exitError      = 1
	exitGateFailed = 2 // the notes were written, but the release gate failed
)

// generate runs the use case and presents the outcome, returning the process
// exit code: exitGateFailed, after the notes are written, when the release gate
// failed.
func generate(
	ctx context.Context, console *terminal.Console, service *application.Service, input application.Input,
) int {
	result, err := service.Run(ctx, input)
	if err != nil {
		console.Failure("\n💥 Failed to generate release notes\n")
		console.Plain(err.Error())

		return exitError
	}

	console.Success(fmt.Sprintf("\n✨ Generated release notes for %d commits", result.CommitCount))
	console.Dim("📄 Written to: " + result.OutputPath)

	failures := result.Notes.GateFailures
	if len(failures) == 0 {
		return exitOK
	}

	console.Failure(fmt.Sprintf("\n🚫 Release gate failed (%d)", len(failures)))

	for _, failure := range failures {
		console.Plain(gateFailureLine(result.Notes, failure))
	}

	return exitGateFailed
}

// gateFailureLine is one gate failure as the console shows it: the reason,
// then the commit's short hash and topic, or the ticket's key and title.
func gateFailureLine(model notes.ReleaseNotes, failure notes.GateFailure) string {
	if failure.Ticket != "" {
		ticket := model.Tickets[failure.Ticket]

		return fmt.Sprintf("   %s: %s %s", failure.Reason, ticket.Key, ticket.Title)
	}

	commit := model.Commits[failure.Commit]

	return fmt.Sprintf("   %s: %s %s", failure.Reason, commit.ShortHash, commit.Topic)
}

// printConfigError shows why the config could not be loaded. Validation
// problems are listed one per line, each naming its key and where the value
// came from (a file and line, the built-in default, an env var, or a flag).
func printConfigError(console *terminal.Console, err error) {
	validationErr, ok := config.AsValidationError(err)
	if !ok {
		console.Failure("💥 " + err.Error())

		return
	}

	console.Failure("\n💥 Configuration validation failed at " + validationErr.Gate.String())

	for _, problem := range validationErr.Problems {
		console.Warn("  • " + problem.String())
	}

	console.Dim("\nFix each key where its value comes from: the named config file, " +
		"the SHIPNOTES_* environment variable, or the --<key>= flag.")
}
