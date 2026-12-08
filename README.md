<p align="center">
  <img src="docs/assets/banner.svg" alt="shipnotes: git history to release notes, annotated with Jira status" width="100%">
</p>

<p align="center">
  <a href="LICENSE"><img src="https://img.shields.io/badge/License-MIT-blue.svg" alt="License: MIT"></a>
</p>

> *Ship notes, not sh\*t notes* — one well-formed release-notes file beats a wall of raw `git log`.

`shipnotes` turns your git history into a release-notes file: Markdown laid out by a template you control, or JSON for other tools. It reads the commits since your last release, sorts them into the groups you define with ordered **routing rules**, and, when you turn Jira on, links each commit to its Jira tickets and their status.

It is **agnostic of your git workflow and commit conventions**: Conventional Commits, Jira keys in the subject, or a naming scheme of your own. Nothing about commit types, groups or ticket statuses is built in; the config decides all of it, and the [templates](templates/) give reasonable defaults to start from.

- **Single static binary.** At runtime it needs only the `git` command, plus network access to the Jira REST API when Jira is enabled.
- **Your groups, your rules.** A `.shipnotes.yml` in the repository decides the sections and how commits land in them. `shipnotes init <template>` writes a starter config from one of the [templates](templates/).
- **Sensible defaults.** The range starts at the newest release tag, and the GitHub links come from your git remote. Jira is opt-in.
- **Override anything for one run.** Every config key is also an environment variable and a `--dotted.key=` flag.

## Contents

- [Install](#install)
- [Quick start](#quick-start)
- [Usage](#usage)
- [Configuration](#configuration)
- [Overriding config for one run](#overriding-config-for-one-run)
- [Already shipped](#already-shipped)
- [Output](#output)
- [Development](#development)

## Install

Download a prebuilt binary from the [latest release](https://github.com/alexander-danilenko/shipnotes/releases/latest). Binaries are available for Linux, macOS, and Windows (amd64 and arm64). Extract it and put `shipnotes` on your `PATH`. Each release also publishes a `checksums.txt` to verify the download. To check your version, run `shipnotes --version`.

Or, with [Go](https://go.dev/dl/) 1.26 or newer:

```bash
# Install the latest release into $GOBIN (usually ~/go/bin):
go install github.com/alexander-danilenko/shipnotes@latest
```

Or build from a clone:

```bash
git clone https://github.com/alexander-danilenko/shipnotes.git
cd shipnotes
go build -o shipnotes .
./shipnotes --help
```

You can also run it without building, straight from a checkout:

```bash
go run . [<ref>] [options]
```

## Quick start

From inside your git repository, create the config once, then generate the notes:

```bash
shipnotes init conventional   # writes .shipnotes.yml in the repository root
shipnotes                     # writes SHIPNOTES.md for the commits since the newest release tag
```

Commit `.shipnotes.yml` so your team shares it. `shipnotes` without a config file stops and tells you to run `shipnotes init`.

Pick the template closest to how your team writes commits:

| Template | For |
|---|---|
| `conventional` | [Conventional Commits](https://www.conventionalcommits.org/), one group per type, Jira off |
| `jira_simple` | a Jira key at the start of each subject (`PROJ-123 Fix login`); groups Changes and Outside Release |
| `jira_conventional` | Conventional Commits naming a Jira key (`feat(PROJ-123): add login`) |
| `example` | every key, with its documentation and default |

Each template skips merge commits. The output is described in [Output](#output).

## Usage

```text
shipnotes [<ref>] [options] [--<config.key>=<value> ...]
shipnotes init <template> [--repo-dir DIR]
```

`<ref>` is where the range starts, and it's **exclusive**: the notes cover `<ref>..HEAD`, oldest commit first. It accepts a commit hash, `HEAD~N`, or a branch or tag name. When you leave it out, the range starts at `git.last_ref`, and when that is unset too, at the newest tag on `git.remote` that `HEAD` already contains.

`init` writes the named template from [`templates/`](templates/) as `.shipnotes.yml` in the repository root and refuses to overwrite an existing config. It must be the first argument.

### Options

- **`-o`, `--output FILE`** — Output file (default: `SHIPNOTES.md`, or `SHIPNOTES.json` with `--format=json`). A relative path is written inside the repository directory.
- **`--format FORMAT`** — `markdown` (default) or `json`.
- **`--repo-dir DIR`** — Root of the git repository to read (default: found by searching from the current directory upward). The config files are read from it, so give the root, not a subdirectory.
- **`--<config.key>=<value>`** — Override one config key for this run. See [Overriding config for one run](#overriding-config-for-one-run).
- **`-v`, `--version`** — Show the version and exit.
- **`-h`, `--help`** — Show full help and exit.

### Examples

```bash
# Everything since the newest release tag:
shipnotes

# Everything since a given tag, as JSON:
shipnotes v1.0.0 --format=json

# Since this branch diverged from main (notes for the current feature branch):
shipnotes $(git merge-base origin/main HEAD)

# Select the release tickets by fix version for this run only (Jira on):
shipnotes --jira.filter.jql="project = PROJ AND fixVersion = earliestUnreleasedVersion(PROJ)"

# Skip chore commits for this run, ahead of every configured routing rule:
shipnotes --routing^='[{"subject":"/^chore/i","actions":["skip","break"]}]'
```

## Configuration

The config is `.shipnotes.yml` in the repository root, with an optional, uncommitted `.shipnotes.local.yml` merged over it. It sets the groups, the routing rules that sort commits into them, the preprocessors that rewrite commit text, Jira, the env files that hold your secrets, and the git and GitHub settings.

A routing rule is a map of conditions, which must all hold, and the actions to run when they do. Conditions combine with `and`, `or` and `not`:

```yaml
routing:
  - subject: /^merge /i
    actions: [skip, break]
  - or:
      - subject: '/^[a-z]+(\([^)]*\))?!:/i'
      - body: /^BREAKING[ -]CHANGE:/m
    actions:
      - add_group: Breaking Changes
  - and:
      - subject: /^revert\b/i
      - not: {subject: /^reapply\b/i}
    actions:
      - add_group: Reverts
```

The conditions are `subject`, `body`, `already_shipped`, and, with Jira on, `ticket_status_label`, `ticket_title`, `ticket_project_code`, `ticket_project_name` and `ticket_filter_match`. A ticket condition holds when any of the commit's tickets matches. Each regex condition takes one `/pattern/flags` regex; write several with `or`.

**Every key is documented, with its default, in [`templates/example.config_template.yml`](templates/example.config_template.yml).** Start from `shipnotes init <template>` and copy what you need from there.

The config's [JSON Schema](schema/shipnotes.schema.json) gives editors with the YAML language server autocomplete and checks; the first line `shipnotes init` writes points at it.

## Overriding config for one run

Any key can be overridden without editing a file. Precedence, lowest to highest: `.shipnotes.yml`, `.shipnotes.local.yml`, environment variable, flag. Every layer is validated, and a problem names where it came from: the file and line, the environment variable, or the flag.

- **Environment variable** — `SHIPNOTES_` plus the key in upper snake case, such as `SHIPNOTES_JIRA_FILTER_JQL`. `shipnotes` also loads the env files listed in `env_files` (see [`.env.example`](.env.example)); a real environment variable wins over them.
- **Flag** — the dotted key, always written with `=`, such as `--jira.filter.jql="fixVersion = earliestUnreleasedVersion(PROJ)"`.

A scalar key takes the text as given. A list key takes a JSON array: `=` replaces the list, `+=` appends to it, and `^=` prepends to it. The environment form of `+=` and `^=` is a `__APPEND` or `__PREPEND` suffix:

```bash
shipnotes --routing+='[{"subject":"/^docs/i","actions":[{"add_group":"Docs"}]}]'
SHIPNOTES_ROUTING__PREPEND='[{"subject":"/^wip/i","actions":["skip","break"]}]' shipnotes
```

## Already shipped

Some work ships ahead of the release it belongs to. A fix lands on `develop`, you cherry-pick just that fix onto a release branch, and it ships from `main`. Weeks later you generate notes for the `develop` range, and the fix is sitting in it, reading as new work.

`shipnotes` recognizes it by reading `git.shipped_ref`. `git cherry-pick -x` records `(cherry picked from commit …)` on the **copy**, naming the original, so the evidence lives on the release branch, not on the commit in your range. `shipnotes` scans that branch for those trailers and flags any commit in your range they name.

The same change can also land twice inside a single range: you apply a fix to `main` directly, then merge `develop` in, and the range holds both copies under different hashes. So `shipnotes` also pairs commits within the range, by a `cherry-pick -x` trailer naming another commit in the range, or by an identical `git patch-id` when the pick carried no trailer. Both copies are flagged. A merge commit has no patch of its own, and a change that was reverted and then reapplied is not treated as a copy.

The flag changes nothing by itself. Route flagged commits with an `already_shipped: true` routing rule, as in [`templates/example.config_template.yml`](templates/example.config_template.yml).

`shipnotes` prints the shipped ref it settled on at the start of every run, because a wrong guess is otherwise silent: if your releases go out from `master` while `origin/HEAD` points at `develop`, the scan finds nothing. A copy behind the start of your range picked without `-x`, or a rewritten original, leaves no evidence. When nothing is found, the output is unchanged.

## GitHub links

Commit subjects often name a pull request, as `fix: login timeout (#1234)`, and messages name other commits, as `This reverts commit abc1234.` List the `github_markdown_links` preprocessor to make those clickable in every template:

```yaml
preprocessors:
  - github_markdown_links  # (#1234) -> [(#1234)](https://github.com/org/repo/pull/1234)
                           # abc1234 -> [abc1234](https://github.com/org/repo/commit/<full hash>)
```

Only references that exist on GitHub are linked, checked with plain git: a pull request when the remote publishes it (`git ls-remote`), a commit when a fetched branch of your GitHub remote contains it. Anything else, such as an issue number in parentheses, stays plain text. The rewrite changes the commit's `topic` and `body`, so the JSON output holds the Markdown links too, while the routing rules, which run first, still match the original text. It needs a repository on `github.com`; without one, `shipnotes` stops instead of writing notes without links.

## Jira links

List the `jira_markdown_links` preprocessor to make the ticket keys in commit subjects and bodies clickable in every template:

```yaml
preprocessors:
  - jira_markdown_links  # PROJ-123 -> [PROJ-123](https://acme.atlassian.net/browse/PROJ-123)
```

Only the keys the commit's own regexes found (`jira.commit_subject_regex`, `jira.commit_body_regex`) are linked, so a word that only looks like a key, such as `UTF-8`, stays plain text. No request checks that the ticket exists. Like `github_markdown_links`, it rewrites the commit's `topic` and `body`, leaves text that is already a link or a URL alone, and the routing rules still match the original text. It needs `jira.enabled: true`.

## Output

The default output is `SHIPNOTES.md`, written by a Go [`text/template`](https://pkg.go.dev/text/template) in `markdown.template`. Without one, shipnotes uses its built-in template: a heading per group over a plain list of commits, then Ungrouped and Missing tickets. The templates `init` writes each carry a template you can edit; the Jira ones list each ticket with its commits under every group:

```markdown
## Fixes

- [PROJ-1](https://acme.atlassian.net/browse/PROJ-1) - Login page
  - ccccccc PROJ-1: fix login typo by `Jane Smith, Bob`
- ddddddd fix flaky upload test by `Bob`
```

**The template reads exactly what `--format=json` writes**, by the same key names, so run `shipnotes --format=json` to see your data. Each kind of item (`commits`, `groups`, `projects`, `tickets`) is a map keyed by hash, name or key, with a matching `*_order` list; walk the list and look each item up with `index`:

```yaml
markdown:
  template: |
    {{- range $group_name := .groups_order }}
      {{- $group := index $.groups $group_name }}
    ## {{ $group_name }}
    {{ range $commit_hash := $group.commits }}
      {{- $commit := index $.commits $commit_hash }}
    - [{{ $commit.short_hash }}]({{ $commit.url }}) {{ $commit.topic }} by {{ $commit.authors | join ", " }}
    {{ end }}
    {{- end }}
```

- Links are ready to print: `$commit.url`, `$ticket.url` and each of `$commit.pull_requests` carry a complete URL, empty when the site is unknown.
- Each group indexes its own tickets (`tickets` and `tickets_order`), so "ticket, then its commits" per group is a plain loop.
- Missing tickets (the Jira filter returned them, no commit in the range carries them) are in `tickets` too, with `missing_in_range: true` and no commits; `missing_tickets` lists their keys, oldest first.
- A key the data does not have is an error, so a typo never prints `<no value>`. A template that does not parse fails validation, naming its line in the config file.
- `join` is the one function added to Go's own: `{{ $commit.authors | join ", " }}`.
- `template: |` keeps the final newline; `|-` drops it. Every rule is in [`templates/example.config_template.yml`](templates/example.config_template.yml).

`--format=json` writes `SHIPNOTES.json`, the same data for other tools. [`schema/shipnotes-output.schema.json`](schema/shipnotes-output.schema.json) is its JSON Schema; every file names it in its `$schema` key, pinned to the shipnotes version that wrote it.

## Development

```bash
go test ./...              # run tests (includes golden-file output tests)
go vet ./...               # built-in static analysis
golangci-lint run ./...    # strict linting (expects 0 issues)
```

For the architecture, project rules, and a Go primer aimed at readers new to the language, see [`CLAUDE.md`](CLAUDE.md).
