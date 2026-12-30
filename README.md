<p align="center">
  <img src="docs/assets/banner.svg" alt="shipnotes: git history to release notes, annotated with Jira status" width="100%">
</p>

<p align="center">
  <a href="https://github.com/alexander-danilenko/shipnotes/actions/workflows/ci.yml"><img src="https://img.shields.io/github/actions/workflow/status/alexander-danilenko/shipnotes/ci.yml?branch=master&label=CI&logo=github" alt="CI"></a>
  <a href="https://codecov.io/gh/alexander-danilenko/shipnotes"><img src="https://img.shields.io/codecov/c/github/alexander-danilenko/shipnotes/master?label=coverage&logo=codecov&logoColor=white" alt="Coverage"></a>
  <a href="https://github.com/alexander-danilenko/shipnotes/releases/latest"><img src="https://img.shields.io/github/v/release/alexander-danilenko/shipnotes?label=release&logo=github&color=e05d44" alt="Latest release"></a>
  <a href="go.mod"><img src="https://img.shields.io/github/go-mod/go-version/alexander-danilenko/shipnotes?label=Go&logo=go&logoColor=white&color=3b6fb6" alt="Go version"></a>
  <a href="https://golangci-lint.run/"><img src="https://img.shields.io/badge/lint-golangci--lint-5bc0de?logo=go&logoColor=white" alt="Lint: golangci-lint"></a>
  <a href="LICENSE"><img src="https://img.shields.io/github/license/alexander-danilenko/shipnotes?label=license&color=7cb342" alt="License: MIT"></a>
</p>

> *Ship notes, not sh\*t notes* — one well-formed release-notes file beats a wall of raw `git log`.

`shipnotes` turns your git history into a release-notes file. It reads the commits since your last release and sorts them into the sections you define. Then it writes Markdown in a layout you control, or JSON for other tools. When you turn Jira on, each commit also shows its Jira tickets and their status.

## Why shipnotes

- **Your commit style, not ours.** Conventional Commits, Jira keys in the subject, or your own naming scheme all work. Your config defines the sections and the rules. The tool has no built-in commit types, groups or ticket statuses.
- **One static binary.** At runtime it needs only the `git` command, plus network access to the Jira REST API when Jira is on.
- **Works with no arguments.** The range starts at your newest release tag, and the GitHub links come from your git remote.
- **Nothing is hidden.** A commit that no rule puts in a section still appears, under "Ungrouped".
- **Finds work that already shipped.** A fix that you cherry-picked to a release branch gets a flag, so it does not read as new work.
- **Change anything for one run.** Every config key is also an environment variable and a `--dotted.key=` flag, which suits CI.

## Contents

- [TL;DR](#tldr)
- [Install](#install)
- [Usage](#usage)
- [Exit codes](#exit-codes)
- [Examples](#examples)
- [Development](#development)

## TL;DR

```bash
shipnotes init conventional   # write .shipnotes.yml once, then commit it
shipnotes                     # write SHIPNOTES.md for the commits since the newest release tag
```

With the `conventional` template, the `SHIPNOTES.md` for a range of (fake) kernel commits looks like this. The real file also links each commit hash to GitHub.

```markdown
## Changelog

### Features

- `17dba74` feat: add /proc/coffee to report the caffeine level of the kernel by `Linus Torvalds`
- `378e27f` feat(sched): let the scheduler take a nap on Friday afternoons by `Linus Torvalds`

### Fixes

- `a906f1c` fix(mm): free the memory we forgot about in 1991 by `Linus Torvalds`
- `67f011f` fix: indent with 8-character tabs, as nature intended by `Linus Torvalds`

### Performance

- `bbd04fb` perf: make the kernel faster by deleting the slow parts by `Linus Torvalds`

### Documentation

- `5f21b51` docs: explain once more why we never break userspace by `Linus Torvalds`

### Ungrouped

- `96d4ec6` it compiles, ship it by `Linus Torvalds`
```

How the configuration works:

1. **Range.** shipnotes reads `<ref>..HEAD`, oldest commit first. Without `<ref>`, the range starts at `git.last_ref`. If that is not set, it starts at the newest tag on `git.remote` that `HEAD` contains.
2. **Config file.** `.shipnotes.yml` in the repository root holds all settings. An optional, uncommitted `.shipnotes.local.yml` merges over it. Without a config file, shipnotes uses its built-in defaults: it lists every commit with no groups, and tells you to run `shipnotes init`.
3. **Groups and routing.** `groups` lists the sections in order. `routing` is an ordered list of rules. Each rule has conditions, combined with `and`, `or` and `not`, plus actions: `add_group: <name>`, `tag: <name>`, `fail: <reason>`, `skip` and `break`.
4. **Preprocessors.** After routing, `github_markdown_links` and `jira_markdown_links` change pull-request numbers, commit hashes and ticket keys into links.
5. **Output.** `--format=json` writes the release data. The Markdown output is a [minijinja](https://docs.rs/minijinja/latest/minijinja/syntax/) template (the syntax of Jinja2) that reads the same JSON, so you control the layout, and `shipnotes render` turns saved JSON into Markdown again without git or Jira.
6. **Overrides.** Precedence, lowest to highest: the built-in defaults, `.shipnotes.yml`, `.shipnotes.local.yml`, `SHIPNOTES_*` environment variable, `--dotted.key=` flag. shipnotes validates every layer. Each problem names its source: the file and line, the variable, or the flag.

Every key, with its documentation and default, is in [`templates/default.config_template.yml`](templates/default.config_template.yml), the built-in defaults every run starts from; without a `.shipnotes.yml` they apply alone, and every commit is listed with no groups. The config's [JSON Schema](schema/shipnotes.schema.json) gives editors with the YAML language server autocomplete and checks.

## Install

Download a prebuilt binary from the [latest release](https://github.com/alexander-danilenko/shipnotes/releases/latest). There are binaries for Linux, macOS and Windows, on amd64 and arm64. Extract the archive and put `shipnotes` on your `PATH`. To verify the download, use the `checksums.txt` file of the release.

With [Go](https://go.dev/dl/) 1.27 or newer, you can install it instead:

```bash
go install github.com/alexander-danilenko/shipnotes@latest
```

To see the installed version, run `shipnotes --version`.

### Choose a starter template

Run `shipnotes init <template>` in your repository, then commit `.shipnotes.yml` so that your team shares it. Choose the template that is nearest to how your team writes commits:

| Template | For |
|---|---|
| `conventional` | [Conventional Commits](https://www.conventionalcommits.org/), one group per type, Jira off |
| `jira_simple` | a Jira key at the start of each subject (`PROJ-123 Fix login`), groups Changes and Outside Release |
| `jira_conventional` | Conventional Commits that name a Jira key (`feat(PROJ-123): add login`) |
| `example` | a worked demo: most keys filled in, with groups, routing and Jira |

Each template skips merge commits.

## Usage

```text
shipnotes [<ref>] [options] [--<config.key>=<value> ...]
shipnotes init <template> [--repo-dir DIR]
shipnotes render <notes.json | -> [--template FILE] [-o FILE | -o -] [--repo-dir DIR] [--<config.key>=<value> ...]
```

`<ref>` is where the range starts, and it is **exclusive**. It can be a commit hash, `HEAD~N`, or a branch or tag name. `init` and `render` must be the first argument. `init` refuses to overwrite a config that exists. See [Render saved notes again](#render-saved-notes-again) for `render`.

| Option | Meaning |
|---|---|
| `-o`, `--output FILE` | Output file. Default: `SHIPNOTES.md`, or `SHIPNOTES.json` with `--format=json`. A relative path is inside the repository. `-o -` writes the notes to stdout instead, so they can be piped. |
| `--format FORMAT` | `markdown` (default) or `json`. |
| `--repo-dir DIR` | Root of the git repository. Default: found from the current directory upward. Give the root, not a subdirectory, because the config is read from it. |
| `--<config.key>=<value>` | Override one config key for this run. See [Override config for one run](#override-config-for-one-run). |
| `-v`, `--version` | Show the version and exit. |
| `-h`, `--help` | Show the full help and exit. |

The notes go to the output file, or to stdout with `-o -`. Progress, warnings and errors always go to stderr, so a pipe gets only the notes.

## Exit codes

The exit codes are part of the stable contract:

| Code | Meaning | Notes written? |
|---|---|---|
| `0` | Success. | Yes |
| `1` | An error: a bad argument, an invalid config, a git or Jira failure. | No |
| `2` | The release gate failed: a `fail` routing action matched, or a `fail_on` check found something. Each failure is printed on stderr and listed under `gate_failures` in the JSON output. | Yes |

On exit code `2` the notes file is complete. A shell `&&` still stops there: `shipnotes && next-step` skips `next-step` when the gate fails, even though the notes are on disk.

## Examples

### Choose the range

```bash
# Everything since the newest release tag:
shipnotes

# Everything since a given tag, as JSON:
shipnotes v1.0.0 --format=json

# The commits of the current feature branch:
shipnotes $(git merge-base origin/main HEAD)

# Copy the notes to the clipboard, or read them with jq, without writing a file:
shipnotes -o - | pbcopy
shipnotes --format=json -o - | jq .groups_order
```

### Sort commits with routing rules

shipnotes runs each commit through the rules from top to bottom. A rule matches when all its conditions hold. Then its actions run: `add_group` adds the commit to a group, `tag` adds a label shown beside the commit as `<kbd>name</kbd>`, `fail` fails the release gate for the commit (see [Block a release in CI](#block-a-release-in-ci)), `skip` leaves the commit out, and `break` stops the later rules. A commit can be in more than one group and carry several tags; each of its tickets lists the tags of all its commits in the JSON output.

```yaml
groups:
  - name: Breaking Changes
  - name: Features
  - name: Reverts

routing:
  # Leave out merge commits.
  - subject: /^merge /i
    actions: [skip, break]

  # "feat!: ..." or a BREAKING CHANGE footer. No break, so the commit
  # also goes into its type's group below.
  - or:
      - subject: '/^[a-z]+(\([^)]*\))?!:/i'
      - body: /^BREAKING[ -]CHANGE:/m
    actions:
      - add_group: Breaking Changes

  - subject: /^feat/i
    actions:
      - add_group: Features

  # A revert, but not a reapply.
  - and:
      - subject: /^revert\b/i
      - not: {subject: /^reapply\b/i}
    actions:
      - add_group: Reverts
```

The conditions are:

- `subject` and `body`: a regex on the first line or on the full commit message.
- `already_shipped`: `true` or `false`. See [Find work that already shipped](#find-work-that-already-shipped).
- Jira only: `ticket_status_label`, `ticket_title`, `ticket_project_code`, `ticket_project_name` and `ticket_filter_match`. A ticket condition holds when any ticket of the commit matches.

Each regex condition takes one regex, written `/pattern/flags` (flags `i`, `m`, `s`). To match one of several patterns, use `or`.

### Add Jira tickets and status

Set `jira.enabled: true`, your site and a regex that finds the ticket key. Keep the email and the API token out of the committed file:

```yaml
jira:
  enabled: true
  base_url: https://acme.atlassian.net
  commit_subject_regex: /\b([A-Z][A-Z0-9]+-[0-9]+)\b/
  email: ${JIRA_EMAIL}        # read from the environment or an env file
  token: ${JIRA_API_TOKEN}
  filter:
    jql: "fixVersion = earliestUnreleasedVersion(PROJ)"   # optional

groups:
  - name: Changes
  - name: Incomplete
  - name: Outside Release

routing:
  # Commits with a ticket that the JQL did not return. Without a JQL,
  # every ticket counts as returned, so this rule matches no commit.
  # A commit with no tickets never matches it.
  - ticket_filter_match: false
    actions:
      - add_group: Outside Release
      - break

  # Commits with a ticket that has a status, and no ticket that is done.
  - and:
      - ticket_status_label: /./
      - not: {ticket_status_label: /^(ready for release|done)$/i}
    actions:
      - add_group: Incomplete
      - break

  # All other commits.
  - subject: /./
    actions:
      - add_group: Changes
```

shipnotes loads the files in `env_files` (default `[.env]`) into the environment. A real environment variable wins over them. A plain token in the committed `.shipnotes.yml` gives a warning. See [`.env.example`](.env.example).

`jira.filter.jql` is optional. Without it, shipnotes loads the tickets that the commits name and nothing more. The JQL only marks which tickets belong to the release:

- **With a JQL:** a ticket that the query returns has `match_filter: true`, and all other tickets have `match_filter: false`. A ticket that the query returns but that no commit in the range carries appears under "Missing tickets".
- **Without a JQL:** every ticket has `match_filter: true`. Thus `ticket_filter_match: false` matches no commit, and there are no missing tickets. You can keep the "Outside Release" rule in the config. It does nothing until you add a JQL.
- **With a JQL that returns no tickets:** every ticket has `match_filter: false`, so `ticket_filter_match: false` matches every commit that has a ticket. shipnotes prints a warning.

A commit with no tickets never matches `ticket_filter_match`, with or without a JQL.

### Block a release in CI

A `fail: <reason>` action fails the release gate for each commit its rule matches. The top-level `fail_on` list adds checks over the whole run: `missing_tickets` (a ticket the JQL returned that no commit carries; needs Jira and `jira.filter.jql`) and `ungrouped` (a commit in no group). shipnotes still writes the notes, prints each failure and exits with code `2`:

```yaml
fail_on: [missing_tickets]

routing:
  - ticket_filter_match: false
    actions:
      - fail: "ticket not in this release's filter"
      - add_group: Outside Release
      - break
```

```bash
# In CI: block the merge when the gate fails, but keep the notes as an artifact.
shipnotes -o SHIPNOTES.md; code=$?
if [ "$code" -eq 2 ]; then echo "Release gate failed"; exit 1; fi
if [ "$code" -ne 0 ]; then echo "shipnotes failed"; exit "$code"; fi
```

`fail` does not stop the rules, and a later `skip` does not hide a commit that failed: it stays in the notes. `--fail_on=[]` turns the run-wide checks off for one run.

### Make links clickable

```yaml
preprocessors:
  - github_markdown_links  # (#1234) -> [(#1234)](https://github.com/org/repo/pull/1234)
                           # abc1234 -> [abc1234](https://github.com/org/repo/commit/<full hash>)
  - jira_markdown_links    # PROJ-123 -> [PROJ-123](https://acme.atlassian.net/browse/PROJ-123)
```

- `github_markdown_links` links only pull requests and commits that exist on GitHub. Plain git checks this, without an API token. An issue number in parentheses stays plain text. It needs a repository on `github.com`. Without one, shipnotes stops.
- `jira_markdown_links` links only the keys that the Jira regexes found in the commit. A word such as `UTF-8` stays plain text. It needs `jira.enabled: true`.

Both change the `topic` and `body` of each commit, so the JSON output holds the links too. Routing rules run first and match the original text.

### Find work that already shipped

Some work ships before the release that it belongs to. For example, a fix lands on `develop`, you cherry-pick it to a release branch, and it ships from `main`. Later, the fix is in the range for `develop` and reads as new work.

shipnotes flags these commits in two ways:

- `git cherry-pick -x` writes `(cherry picked from commit …)` on the copy. shipnotes reads these lines on `git.shipped_ref` (default: `origin/HEAD`) and flags the commits in your range that they name.
- If both copies of a change are in one range, shipnotes pairs them by a `-x` line or by an identical `git patch-id`, and flags both.

The flag changes nothing by itself. To route flagged commits, add a rule:

```yaml
routing:
  - already_shipped: true
    actions:
      - add_group: Already shipped
      - break
```

At the start of each run, shipnotes prints the shipped ref that it uses. If your releases ship from `master` but `origin/HEAD` points at `develop`, the scan finds nothing. In that case, set `git.shipped_ref`. A copy behind the range start that was picked without `-x` leaves no evidence.

### Write your own Markdown template

Templates use [minijinja](https://github.com/mitsuhiko/minijinja), which has the syntax of [Jinja2](https://jinja.palletsprojects.com/). Its documentation describes the [syntax](https://docs.rs/minijinja/latest/minijinja/syntax/), the [filters](https://docs.rs/minijinja/latest/minijinja/filters/), the [tests](https://docs.rs/minijinja/latest/minijinja/tests/) and the [functions](https://docs.rs/minijinja/latest/minijinja/functions/). shipnotes uses the [Go version](https://pkg.go.dev/github.com/mitsuhiko/minijinja/minijinja-go/v3), which does not have all the filters.

The template reads exactly what `--format=json` writes, with the same key names. To see your data, run `shipnotes --format=json`. Each kind of item (`commits`, `groups`, `projects`, `tickets`) is a map with a matching `*_order` list. Walk the list and look up each item in the map:

```yaml
markdown:
  template: |
    # Release notes

    {%- for group_name in groups_order %}
      {%- set group = groups[group_name] %}

    ## {{ group_name }}
    {% for commit_hash in group.commits %}
      {%- set commit = commits[commit_hash] %}
    - [{{ commit.short_hash }}]({{ commit.url }}) {{ commit.topic }} by {{ commit.authors | join(", ") }}
    {%- endfor %}
    {%- endfor %}
```

The Jira templates list each ticket with its commits under every group:

```markdown
### Fixes

- [PROJ-1](https://acme.atlassian.net/browse/PROJ-1) - Login page
  - `ccccccc` PROJ-1: fix login typo by `Jane Smith, Bob`
- `ddddddd` fix flaky upload test by `Bob`
```

- Links are complete URLs: `commit.url`, `ticket.url` and each item of `commit.pull_requests`. A URL is empty when the site is unknown.
- Each group has its own `tickets` and `tickets_order`, so "ticket, then its commits" in a group is a plain loop.
- A key that the data does not have is an error that gives the line in the template, so a typo never prints an empty text. The one key that a template cannot read is `$schema`.
- A tag alone on its line leaves an empty line in the output. `{%-` removes the spaces and line breaks before the tag, and `-%}` removes those after it.
- `template: |` keeps the final newline. `|-` removes it.

Without `markdown.template`, shipnotes uses its built-in template, the default in `templates/default.config_template.yml`: a heading per group over a list of commits, then Ungrouped and Missing tickets. With no groups, it lists the commits with no headings. [`schema/shipnotes-output.schema.json`](schema/shipnotes-output.schema.json) is the JSON Schema of the output.

### Test a template in the playground

You can test your template on your own data in the [minijinja playground](https://mitsuhiko.github.io/minijinja/). It shows the result while you type, and you install nothing.

1. Run `shipnotes --format=json`. It writes your data to `SHIPNOTES.json`.
2. Paste the content of `SHIPNOTES.json` into the **Context** tab.
3. Double-click the template name `index.html` and change it to `notes.md`. With an `.html` name, the playground escapes characters such as `&` and `<`.
4. Paste your template, without the indentation that it has in `.shipnotes.yml`.
5. In the settings, set **Undefined behavior** to **Strict** and turn on **Keep trailing newline**. shipnotes uses the same settings.

The playground puts the template and the data in the address of the page. Do not share that link if your notes are private. To test on your computer instead, use `shipnotes render`, as the next section shows. It is also the final check, because the playground runs the Rust version of minijinja, which has more filters.

### Render saved notes again

`shipnotes render` turns a document that `--format=json` wrote back into Markdown. It reads no git and calls no Jira, so you gather once and render as often as you like: to try a template edit, to write one set of notes per audience, or after `jq` or a person changed the facts.

```bash
# Gather once, then render with the config's template, or another one:
shipnotes --format=json
shipnotes render SHIPNOTES.json -o -
shipnotes render SHIPNOTES.json --template qa.tmpl -o QA.md

# Read from stdin with "-", and publish the result:
shipnotes --format=json -o - | jq '.' | shipnotes render - -o - | gh release create v1.2.0 -F -
```

- Relative paths (the input, `--template` and `-o`) are all inside the repository, so `shipnotes render SHIPNOTES.json` finds what `shipnotes --format=json` wrote from any folder. `-` reads stdin.
- The template is `--template FILE`, else `markdown.template` from the config, else the built-in one. Without a config file, `render` uses the built-in template.
- `render` loads the config like a normal run, so with `jira.enabled: true` the Jira credentials must still be set, although `render` never calls Jira.
- The input is checked strictly. A key that the schema does not list is an error, so an added key cannot be silently dropped. A `$schema` from another major version of shipnotes is refused; a document without `$schema` is accepted.
- `render` writes Markdown only, takes no `<ref>` or `--format`, and changes no value: `generated_at` stays as gathered. To read a branch named `render`, write `shipnotes -- render`.

### Override config for one run

- **Environment variable:** `SHIPNOTES_` plus the key in upper snake case, such as `SHIPNOTES_JIRA_FILTER_JQL`.
- **Flag:** the dotted key, always with `=`, such as `--jira.filter.jql="fixVersion = 1.2"`.

A scalar key takes the text as given. A list key takes a JSON array: `=` replaces the list, `+=` appends to it and `^=` prepends to it. The environment form of `+=` and `^=` is a `__APPEND` or `__PREPEND` suffix:

```bash
# Skip chore commits for this run, before all configured rules:
shipnotes --routing^='[{"subject":"/^chore/i","actions":["skip","break"]}]'

# Add a Docs group rule at the end:
shipnotes --routing+='[{"subject":"/^docs/i","actions":[{"add_group":"Docs"}]}]'

# The same as the first example, from the environment:
SHIPNOTES_ROUTING__PREPEND='[{"subject":"/^chore/i","actions":["skip","break"]}]' shipnotes
```

## Development

```bash
go test ./...              # run the tests, including the golden-file output tests
go vet ./...               # run the built-in static analysis
golangci-lint run ./...    # run the strict linter (expects 0 issues)
```

For the design of shipnotes, read [`ARCHITECTURE.md`](ARCHITECTURE.md). For the project rules, read [`CLAUDE.md`](CLAUDE.md).

shipnotes writes its own release notes: from 1.0.0 on, every [GitHub Release](https://github.com/alexander-danilenko/shipnotes/releases) body is generated by shipnotes from this repository's history, configured by [`.shipnotes.yml`](.shipnotes.yml).

The Go gopher was designed by [Renee French](https://reneefrench.blogspot.com/) and is licensed under [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/). The banner uses the head from the [vector](https://github.com/golang-samples/gopher-vector) by Takuya Ueda ([CC BY 3.0](https://creativecommons.org/licenses/by/3.0/)), with a cap and a pipe added.
