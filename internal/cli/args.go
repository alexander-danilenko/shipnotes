package cli

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"

	"github.com/alexander-danilenko/shipnotes/internal/infrastructure/config"
	"github.com/alexander-danilenko/shipnotes/templates"
)

// stdoutTarget is the -o value that writes the notes to standard output. As
// render's input, the same "-" reads standard input.
const stdoutTarget = "-"

// renderCommand is the first argument that selects `shipnotes render`.
const renderCommand = "render"

// The output formats --format accepts.
const (
	formatMarkdown = "markdown"
	formatJSON     = "json"
)

// options holds the parsed command-line arguments.
type options struct {
	// init is set when the first argument is `init`: write a starter config and exit.
	init bool
	// template is the config template init writes, such as "conventional".
	template string
	// render is set when the first argument is `render`: render a saved JSON
	// document instead of reading git.
	render bool
	// input is the JSON document render reads, or "-" for standard input.
	input string
	// templateFile is render's --template: a Markdown template file that wins
	// over markdown.template from the config.
	templateFile string
	// ref is the positional range start, or "" to take it from the config
	// (git.last_ref) or the newest release tag.
	ref string
	// output is the -o/--output path, "-" for standard output, or "" for
	// SHIPNOTES.md / SHIPNOTES.json.
	output string
	// format is "markdown" or "json". It is "" until parseArgs fills in the
	// default, so an explicit --format can be told apart (render rejects it).
	format  string
	repoDir string
	// workdirs are the --workdir folders as typed, in command-line order. Empty
	// selects every commit in the range.
	workdirs []string
	// overrides are the `--<dotted.path>=value` config flags, in command-line
	// order. They are applied after the env overrides, so a flag wins.
	overrides []config.Override
	// showVersion is set by -v/--version; it makes the program print its
	// version and exit, without reading any config.
	showVersion bool
}

// registerFlags declares the fixed per-run flags on fs, binding each to its
// destination in opts. Config keys are not flags here: the pre-scan in
// parseArgs takes them out first (KTD9).
func registerFlags(fs *flag.FlagSet, opts *options) {
	fs.StringVar(&opts.output, "o", "", "Output file path")
	fs.StringVar(&opts.output, "output", "", "Output file path")
	fs.StringVar(&opts.format, "format", "", "Output format: markdown or json")
	fs.StringVar(&opts.templateFile, "template", "", "Markdown template file (render only)")
	fs.StringVar(&opts.repoDir, "repo-dir", "", "Git repository directory (defaults to current directory)")
	fs.Func("workdir", "Select the commits that change this folder (repeatable)", func(folder string) error {
		if folder == "" {
			return errors.New("the folder is empty; write . for the repository directory")
		}

		opts.workdirs = append(opts.workdirs, folder)

		return nil
	})
	fs.BoolVar(&opts.showVersion, "v", false, "Show the version and exit")
	fs.BoolVar(&opts.showVersion, "version", false, "Show the version and exit")

	// Silence flag's own output. By default it writes the error message AND the
	// full usage to stderr on any parse error; we report the error (with a help
	// pointer) ourselves and print the full help only for an explicit -h/--help.
	fs.SetOutput(io.Discard)
	fs.Usage = func() {}
}

// usageText is the full --help output: what the tool does, every flag, how
// config keys are overridden, and worked examples.
const usageText = `shipnotes — generate release notes from git history.

It reads the commits from <ref> (exclusive) up to HEAD, puts them into groups
with the routing rules in .shipnotes.yml, optionally looks their tickets up in
Jira, and writes the notes as Markdown or JSON.

Usage:
  shipnotes [<ref>] [options] [--<config.key>=<value> ...]
  shipnotes init <template> [--repo-dir DIR]
  shipnotes render <notes.json | -> [--template FILE] [-o FILE | -o -]
                   [--repo-dir DIR] [--<config.key>=<value> ...]

Commands:
  init <template>     Write a config template as .shipnotes.yml in the
                      repository root. It refuses to overwrite an existing
                      config file. Templates:
                        conventional       Conventional Commits, Jira off
                        jira_simple        a Jira key starts each subject
                        jira_conventional  Conventional Commits with Jira keys
                        example            every key, documented
  render <file | ->   Render a document that --format=json wrote (or stdin,
                      for "-") to Markdown, with no git and no Jira calls.
                      Relative input, --template and -o paths are inside
                      the repository directory. The template is --template FILE, else markdown.template
                      from the config, else the built-in one. It loads the
                      config like a normal run, so with jira.enabled the Jira
                      credentials must still be set. The document is checked
                      strictly: an unknown key is an error, and a $schema
                      pinned to another major version is refused. It takes no
                      <ref> and no --format. To read from a branch named
                      "render" instead, write: shipnotes -- render

Argument:
  <ref>               Where the range starts (exclusive): a commit hash, HEAD~N,
                      or a branch or tag name. Optional: it defaults to
                      git.last_ref, then to the newest tag on the remote that
                      HEAD already contains.

Options:
  -o, --output FILE   Output file (default: SHIPNOTES.md, or SHIPNOTES.json with
                      --format=json). A relative path is written inside the
                      repository directory. "-o -" writes the notes to stdout
                      instead. Progress, warnings and errors always go to
                      stderr, so a pipe gets only the notes.
  --format FORMAT     markdown (default) or json. The Markdown is rendered with
                      markdown.template from the config, or the built-in
                      template; it reads the same data the JSON holds.
  --repo-dir DIR      Git repository to read (default: auto-detected from the
                      current directory upward). The config files are read
                      from its root.
  --workdir FOLDER    Keep only the commits that change a file in this folder.
                      Repeat it to add folders. It is a plain folder, not a
                      pattern, and a relative one starts at the repository
                      directory. A merge commit is compared with its first
                      parent. The newest tag can belong to another project of
                      the repository, so give <ref> too. Needs git 2.31 or newer.
  -v, --version       Show the version and exit.
  -h, --help          Show this help and exit.

Configuration:
  The config is .shipnotes.yml in the repository root, with an optional,
  uncommitted .shipnotes.local.yml merged over it. Any key can be overridden for
  one run, lowest to highest precedence: main file, local file, environment
  variable, flag.

  Env files: env_files lists .env files whose variables join the environment
  (default: .env). Relative paths start at the config file's folder, ~/ is the
  home folder, and missing files are skipped. The first file to set a variable
  wins, and a real environment variable wins over every file.

  Environment: SHIPNOTES_ plus the key in upper snake case, for example
    SHIPNOTES_JIRA_FILTER_JQL="fixVersion = earliestUnreleasedVersion(PROJ)"
  Flag: the dotted key path, always with "=", for example
    --jira.filter.jql="fixVersion = earliestUnreleasedVersion(PROJ)"

  A scalar key takes the text as is. A list key takes a JSON array: "=" replaces
  the list, "+=" appends to it and "^=" prepends to it, for example
    --routing^='[{"subject":"/^chore/i","actions":["skip","break"]}]'
  The environment form of "+=" and "^=" is a __APPEND or __PREPEND suffix.

Examples:
  # Create the config, then generate notes since the last release tag:
  shipnotes init conventional
  shipnotes

  # Everything since a given tag, as JSON:
  shipnotes v1.0.0 --format=json

  # Select the release tickets by fix version for this run only:
  shipnotes --jira.filter.jql="project = PROJ AND fixVersion = earliestUnreleasedVersion(PROJ)"

  # Since this branch diverged from main:
  shipnotes $(git merge-base origin/main HEAD)

  # One project of a monorepo, with its documentation:
  shipnotes v1.4.0 --workdir ./backend --workdir ./docs/backend

  # Copy the notes to the clipboard without writing a file:
  shipnotes -o - | pbcopy

  # Gather once, then try a template without git or Jira:
  shipnotes --format=json
  shipnotes render SHIPNOTES.json --template qa.tmpl -o -

  # Edit the facts between gather and render, then publish:
  shipnotes --format=json -o - | jq '...' | shipnotes render - -o - |
    gh release create v1.2.0 -F -
`

// parseArgs reads the arguments: an optional leading `init` or `render`, the
// config-key overrides, the fixed flags, and the positionals, then checks them
// for the command they belong to. Flags may appear before or after a
// positional argument.
func parseArgs(args []string) (options, error) {
	var opts options

	if len(args) > 0 && args[0] == "init" {
		opts.init = true
		args = args[1:]
	} else if len(args) > 0 && args[0] == renderCommand {
		opts.render = true
		args = args[1:]
	}

	// Everything after a literal "--" is a positional argument, never a flag.
	flagArgs, afterTerminator := splitAtTerminator(args)

	// Take the config-key overrides out first: stdlib flag would reject them as
	// unknown flags. A path that is not a config key is still taken out here
	// and reported by validation, so the error names the key.
	var fixed []string

	for _, arg := range flagArgs {
		if override, ok := config.FlagOverride(arg); ok {
			opts.overrides = append(opts.overrides, override)

			continue
		}

		fixed = append(fixed, arg)
	}

	positionals, err := parseFlags(fixed, &opts)
	if err != nil {
		return options{}, err
	}

	positionals = append(positionals, afterTerminator...)

	// --version needs nothing else, so it is accepted with any other arguments.
	switch {
	case opts.showVersion:
		return opts, nil
	case opts.render:
		return renderOptions(opts, positionals)
	case opts.init:
		return initOptions(opts, positionals)
	default:
		return runOptions(opts, positionals)
	}
}

// initOptions checks the arguments of `shipnotes init`: one template name.
func initOptions(opts options, positionals []string) (options, error) {
	if len(positionals) != 1 || len(opts.overrides) > 0 || opts.format != "" || opts.templateFile != "" ||
		len(opts.workdirs) > 0 {
		return options{}, fmt.Errorf("init takes one template name (%s) and no option but --repo-dir",
			strings.Join(templates.Names(), ", "))
	}

	opts.template = positionals[0]

	return opts, nil
}

// runOptions checks the arguments of a normal run: a known --format (markdown
// by default), no --template, and at most one positional range start.
func runOptions(opts options, positionals []string) (options, error) {
	if opts.templateFile != "" {
		return options{}, errors.New("--template works only with render; a run takes markdown.template from the config")
	}

	if opts.format == "" {
		opts.format = formatMarkdown
	}

	if opts.format != formatMarkdown && opts.format != formatJSON {
		return options{}, fmt.Errorf("invalid --format %q: expected %q or %q", opts.format, formatJSON, formatMarkdown)
	}

	switch len(positionals) {
	case 0:
		return opts, nil
	case 1:
		opts.ref = positionals[0]

		return opts, nil
	default:
		return options{}, fmt.Errorf("unexpected extra arguments: %v", positionals[1:])
	}
}

// renderOptions checks the arguments of `shipnotes render`: exactly one input
// (a file or "-"), no --format, since render writes Markdown only, and no
// --workdir, since the commits of a saved document are already selected.
func renderOptions(opts options, positionals []string) (options, error) {
	if opts.format != "" {
		return options{}, errors.New("render writes Markdown only and takes no --format")
	}

	if len(opts.workdirs) > 0 {
		return options{}, errors.New("render reads no commits and takes no --workdir")
	}

	if len(positionals) != 1 {
		return options{}, errors.New("render takes one input: a JSON file that --format=json wrote, or - for stdin")
	}

	opts.format = formatMarkdown
	opts.input = positionals[0]

	return opts, nil
}

// parseFlags parses the fixed flags into opts and returns the positional
// arguments. flag.Parse stops at the first non-flag token, so it collects that
// token and keeps parsing the rest.
func parseFlags(args []string, opts *options) ([]string, error) {
	fs := flag.NewFlagSet("shipnotes", flag.ContinueOnError)
	registerFlags(fs, opts)

	var positionals []string

	for len(args) > 0 {
		if err := fs.Parse(args); err != nil {
			return nil, err
		}

		args = fs.Args()
		if len(args) == 0 {
			break
		}

		positionals = append(positionals, args[0])
		args = args[1:]
	}

	return positionals, nil
}

// outputPath returns the -o value, or the default file name for the format.
func (o options) outputPath() string {
	switch {
	case o.output != "":
		return o.output
	case o.format == formatJSON:
		return "SHIPNOTES.json"
	default:
		return "SHIPNOTES.md"
	}
}

// splitAtTerminator divides args at the first literal "--" token. Everything
// before it is subject to flag parsing; everything after it is returned as
// verbatim positional arguments. When there is no "--", after is nil.
func splitAtTerminator(args []string) (before, after []string) {
	for i, arg := range args {
		if arg == "--" {
			return args[:i], args[i+1:]
		}
	}

	return args, nil
}
