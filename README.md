<p align="center">
  <img src="docs/assets/banner.svg" alt="shipnotes: git history to release notes, annotated with Jira status" width="100%">
</p>

<p align="center">
  <a href="https://github.com/alexander-danilenko/shipnotes/actions/workflows/rust.yml"><img src="https://img.shields.io/github/actions/workflow/status/alexander-danilenko/shipnotes/rust.yml?branch=master&label=CI&logo=github" alt="CI"></a>
  <a href="https://github.com/alexander-danilenko/shipnotes/releases/latest"><img src="https://img.shields.io/github/v/release/alexander-danilenko/shipnotes?label=release&logo=github&color=e05d44" alt="Latest release"></a>
  <a href="LICENSE"><img src="https://img.shields.io/github/license/alexander-danilenko/shipnotes?label=license&color=7cb342" alt="License: MIT"></a>
</p>

> *Ship notes, not sh\*t notes*: one well-formed release-notes file beats a wall of raw `git log`.

`shipnotes` turns your git history into a release-notes file. It reads the commits since your last release and sorts them into the sections you define. Then it writes Markdown in a layout you control, or JSON for other tools. When you turn Jira on, each commit also shows its Jira tickets and their status.

## Why shipnotes

- **Your commit style, not ours.** Conventional Commits, Jira keys in the subject, or your own naming scheme all work. Your config defines the sections and the rules. The tool has no built-in commit types, groups or ticket statuses.
- **One binary.** At runtime it needs only the `git` command, plus network access to the Jira REST API when Jira is on.
- **Works with no arguments.** The range starts at your newest release tag, and the GitHub links come from your git remote.
- **Nothing is hidden.** A commit that no rule puts in a section still appears, under "Ungrouped".
- **Finds work that already shipped.** A fix that you cherry-picked to a release branch gets a flag, so it does not read as new work.
- **Change anything for one run.** Every config key is also an environment variable and a `--dotted.key=` flag, which suits CI.

## Contents

- [Quick start](#quick-start)
- [Install](#install)
- [Usage](#usage)
- [Configuration](#configuration)
- [Jira](#jira)
- [Block a release in CI](#block-a-release-in-ci)
- [Links in the text](#links-in-the-text)
- [Work that already shipped](#work-that-already-shipped)
- [Your own Markdown template](#your-own-markdown-template)
- [Render saved notes again](#render-saved-notes-again)
- [Breaking changes in 2.0](#breaking-changes-in-20)
- [Development](#development)

## Quick start

```bash
shipnotes init conventional   # write .shipnotes.yml once, then commit it
shipnotes                     # write SHIPNOTES.md for the commits since the newest release tag
```

With the `conventional` template, the notes for some (fake) kernel commits look like this. The real file also links each hash to GitHub.

```markdown
## Changelog

### Features

- `17dba74` feat: add /proc/coffee to report the caffeine level of the kernel by `Linus Torvalds`
- `378e27f` feat(sched): let the scheduler take a nap on Friday afternoons by `Linus Torvalds`

### Fixes

- `a906f1c` fix(mm): free the memory we forgot about in 1991 by `Linus Torvalds`

### Ungrouped

- `96d4ec6` it compiles, ship it by `Linus Torvalds`
```

Choose the template that is nearest to how your team writes commits:

| Template | For |
|---|---|
| `conventional` | [Conventional Commits](https://www.conventionalcommits.org/), one group per type, Jira off |
| `jira_simple` | a Jira key at the start of each subject (`PROJ-123 Fix login`) |
| `jira_conventional` | Conventional Commits that name a Jira key (`feat(PROJ-123): add login`) |
| `example` | a demo with most keys filled in |

## Install

This page describes version 2, so its examples need shipnotes 2.0.0 or later.

- **Binary:** download the archive for Linux, macOS or Windows, on amd64 or arm64, from the [latest release](https://github.com/alexander-danilenko/shipnotes/releases/latest). Extract it and put `shipnotes` on your `PATH`. To verify the download, use the `checksums.txt` file of the release.
- **With [Rust](https://rustup.rs/):** `cargo install shipnotes --locked`

To see the installed version, run `shipnotes --version`.

## Usage

```text
shipnotes [<ref>] [options] [--<config.key>=<value> ...]
shipnotes init <template> [--repo-dir DIR]
shipnotes render <notes.json | -> [--template FILE] [-o FILE] [--repo-dir DIR] [--<config.key>=<value> ...]
```

The notes cover `<ref>..HEAD`, so `<ref>` itself is **not** in them. It is a commit hash, `HEAD~N`, a branch or a tag. Without it, the range starts at `git.last_ref`, then at the newest tag on the remote that `HEAD` contains. To name a branch `init` or `render`, write `shipnotes -- render`.

| Option | Meaning |
|---|---|
| `-o`, `--output FILE` | The output file. Default: `SHIPNOTES.md`, or `SHIPNOTES.json` with `--format=json`. A relative path starts at the repository root. `-o -` writes to stdout. |
| `--format FORMAT` | `markdown` (default) or `json`. |
| `--repo-dir DIR` | The root of the repository, which holds the config. Default: `SHIPNOTES_REPO_DIR`, then the repository around the current folder. |
| `--<config.key>=<value>` | Set one config key for this run. See [Change the config for one run](#change-the-config-for-one-run). |
| `-v`, `--version` and `-h`, `--help` | Show the version or the help. |

```bash
# Everything after a tag, as JSON:
shipnotes v1.0.0 --format=json

# The commits of the current feature branch:
shipnotes $(git merge-base origin/main HEAD)

# Copy the notes to the clipboard, or read them with jq, without a file:
shipnotes -o - | pbcopy
shipnotes --format=json -o - | jq .groups_order
```

Progress, warnings and errors go to stderr, so a pipe gets only the notes. The exit codes are part of the stable contract:

| Code | Meaning | Notes written? |
|---|---|---|
| `0` | Success. | Yes |
| `1` | An error: a wrong argument or config, or a failure of git or Jira. | No |
| `2` | The release gate failed. See [Block a release in CI](#block-a-release-in-ci). | Yes |

## Configuration

`.shipnotes.yml` (or `.shipnotes.yaml`) in the root of the repository holds all settings. Commit it, so that your team shares it. Without it, the notes are one list of all commits. [`templates/default.yml`](templates/default.yml) describes every key with its default. The [JSON Schema](schema/shipnotes.schema.json) gives completion and checks in editors that support it for YAML. The first line of a config that `shipnotes init` writes names it.

### Sort commits with routing rules

`groups` lists the sections in order. Each commit goes through the `routing` rules from top to bottom. A rule matches when all its conditions hold, and then its actions run:

```yaml
groups:
  - name: Breaking Changes
  - name: Features
  - name: Reverts

routing:
  # Leave out merge commits.
  - subject: '/^merge /i'
    actions: [skip, break]

  # "feat!: ..." or a BREAKING CHANGE footer. There is no break, so the commit
  # also joins the group of its type below.
  - or:
      - subject: '/^[a-z]+(\([^)]*\))?!:/i'
      - body: '/^BREAKING[ -]CHANGE:/m'
    actions:
      - add_group: Breaking Changes

  - subject: '/^feat\b/i'
    actions:
      - add_group: Features

  # A revert, but not the revert of a revert.
  - subject: '/^revert\b/i'
    not:
      subject: '/^revert "revert\b/i'
    actions:
      - add_group: Reverts
```

| Action | What it does |
|---|---|
| `add_group: <name>` | Adds the commit to a group. A commit can be in more than one. |
| `tag: <name>` | Shows a label beside the commit, as `<kbd>name</kbd>`. |
| `fail: <reason>` | Fails the release gate for the commit. |
| `skip` | Leaves the commit out. The JSON output still lists it, under `skipped_commits`. |
| `break` | Stops the later rules. |

The conditions are:

- `subject` and `body`: a regex on the first line, or on the whole message.
- `already_shipped`: `true` or `false`. See [Work that already shipped](#work-that-already-shipped).
- With Jira only: `ticket_status_label`, `ticket_title`, `ticket_project_code`, `ticket_project_name` and `ticket_filter_match`. One matching ticket of the commit is enough.
- `and` and `or` take a list of conditions, and `not` takes a map of them.

Write a [regex](https://docs.rs/regex/latest/regex/#syntax) as `'/pattern/flags'`, with the flags `i`, `m` and `s`. The single quotes matter: without them, YAML can end the text at a colon or at a `#`, and in double quotes it changes each backslash. There is no lookahead: use `not`.

### Change the config for one run

The layers, from the lowest to the highest: the built-in defaults, `.shipnotes.yml`, an optional `.shipnotes.local.yml` that you do not commit, environment variables, flags. An error in the config names the file and line, the variable or the flag.

- **Variable:** `SHIPNOTES_` and the key in upper case, with `_` for each dot, such as `SHIPNOTES_JIRA_FILTER_JQL`.
- **Flag:** the key with its dots, always with `=`, such as `--jira.filter.jql="fixVersion = 1.2"`.

Maps merge key by key, and any other value replaces the one below it whole. To clear a value of a lower layer, set it to `""` or `null`, or a list to `[]`.

A list takes a JSON array: `=` replaces the list, `+=` adds to its end and `^=` adds to its start. For a variable, use the endings `__APPEND` and `__PREPEND`:

```bash
# Leave out the chore commits in this run, before all other rules:
shipnotes --routing^='[{"subject":"/^chore/i","actions":["skip","break"]}]'

# The same with a variable:
SHIPNOTES_ROUTING__PREPEND='[{"subject":"/^chore/i","actions":["skip","break"]}]' shipnotes
```

## Jira

Turn Jira on, name your site, and give a regex that finds the ticket keys. Keep the email and the API token out of the committed file:

```yaml
jira:
  enabled: true
  base_url: https://acme.atlassian.net
  commit_subject_regex: '/\b[A-Z][A-Z0-9]+-[0-9]+\b/'
  email: ${JIRA_EMAIL} # from the environment or an env file
  token: ${JIRA_API_TOKEN}
  filter:
    jql: fixVersion = earliestUnreleasedVersion(PROJ) # optional

groups:
  - name: Changes
  - name: Incomplete
  - name: Outside Release

routing:
  # Commits with a ticket that the query did not return.
  - ticket_filter_match: false
    actions:
      - add_group: Outside Release
      - break

  # Commits with a ticket that has a status, and no ticket that is done.
  - ticket_status_label: '/./'
    not:
      ticket_status_label: '/^(ready for release|done)$/i'
    actions:
      - add_group: Incomplete
      - break

  # All other commits.
  - actions:
      - add_group: Changes
```

shipnotes reads the files in `env_files` (default `[".env"]`), and a real environment variable wins over them. See [`.env.example`](.env.example). A plain token in `.shipnotes.yml` gives a warning.

`jira.filter.jql` tells which tickets belong to the release. All tickets of the commits stay in the notes:

- **With a query,** `match_filter` tells whether the query returned the ticket. A ticket that it returned and that no commit carries is listed under "Missing tickets".
- **Without a query,** every ticket counts as returned. A rule with `ticket_filter_match: false` then does nothing, so you can keep it.
- **A commit without tickets** never matches a `ticket_*` condition.

To load more Jira fields for a template, list them in `jira.fields`.

## Block a release in CI

The action `fail` fails the release gate for a commit. The list `fail_on` adds checks of the whole run: `missing_tickets` (needs `jira.filter.jql`) and `ungrouped`. shipnotes still writes the notes, prints each failure and exits with code `2`. The JSON output lists them under `gate_failures`.

```yaml
fail_on:
  - missing_tickets

groups:
  - name: Outside Release

routing:
  - ticket_filter_match: false
    actions:
      - fail: the ticket is not in this release
      - add_group: Outside Release
      - break
```

```bash
# In CI: stop when the gate fails, but keep the notes.
code=0; shipnotes -o SHIPNOTES.md || code=$?
if [ "$code" -eq 2 ]; then echo "Release gate failed"; exit 1; fi
if [ "$code" -ne 0 ]; then echo "shipnotes failed"; exit "$code"; fi
```

`fail` does not stop the rules, and a later `skip` does not hide a commit that failed. `--fail_on=[]` turns the checks of the whole run off once.

## Links in the text

```yaml
preprocessors:
  - github_markdown_links
  - jira_markdown_links
```

- `github_markdown_links` makes links from `(#1234)` and from short commit hashes, if they exist on GitHub. Plain git checks this, without an API token. It needs a repository on `github.com`.
- `jira_markdown_links` makes links from the ticket keys that the Jira regexes found. It needs `jira.enabled: true`.

The rules run first and see the original text. The JSON output has the links too.

## Work that already shipped

A fix lands on `develop`, you cherry-pick it to a release branch, and it ships from there. In the next release of `develop`, it reads as new work. shipnotes flags such commits in two ways:

- `git cherry-pick -x` writes `(cherry picked from commit ...)` on the copy. shipnotes reads these lines on `git.shipped_ref` (default: the default branch of the remote).
- When both copies of a change are in the range, shipnotes finds them by such a line or by an equal `git patch-id`, and flags both.

The flag changes nothing until a rule uses it:

```yaml
groups:
  - name: Already shipped

routing:
  - already_shipped: true
    actions:
      - add_group: Already shipped
      - break
```

Each run prints the shipped ref that it reads. If you release from `master` but the default branch is `develop`, shipnotes finds nothing until you set `git.shipped_ref`. A copy from before the range that was picked without `-x` leaves no evidence.

## Your own Markdown template

`markdown.template` is a [`minijinja`](https://docs.rs/minijinja) template. It reads exactly what `--format=json` writes, so run that to see your data. Each kind of item (`commits`, `groups`, `projects`, `tickets`) is a map with an `*_order` list beside it. Go through the list, and find each item in the map:

```yaml
markdown:
  template: |
    # Release notes
    {% for group_name in groups_order %}
      {%- set group = groups[group_name] %}
    ## {{ group_name }}
    {% for commit_hash in group.commits %}
      {%- set commit = commits[commit_hash] %}
    - [{{ commit.short_hash }}]({{ commit.url }}) {{ commit.topic }} by {{ commit.authors | join(", ") }}
    {%- endfor %}
    {% endfor -%}
```

- This example leaves out the commits without a group. They are in the list `ungrouped`.
- Links are complete: `commit.url`, `ticket.url` and the `url` of each item in `commit.pull_requests`. A URL is empty when the site is not known.
- With Jira on, `jira_url` is the address of the Jira site. `[All tickets]({{ run.jira_filter_url }})` links to the Jira page with the tickets of `jira.filter.jql`. Without a query, `run.jira_filter_url` is empty.
- Each group has its own `tickets` and `tickets_order`, so "a ticket, then its commits" is a plain loop. [`templates/jira_simple.yml`](templates/jira_simple.yml) does this.
- A key that the data does not have is an error, so a typo leaves no gap in the notes.
- `{%-` and `-%}` remove the blank space before and after a tag.

The built-in template and more about the language are in [`templates/default.yml`](templates/default.yml). The [JSON Schema of the output](schema/shipnotes-output.schema.json) describes the data.

## Render saved notes again

`shipnotes render` makes Markdown from saved JSON. It uses no git and no Jira, so you can try a template, write notes for more than one audience, or change the facts with `jq` first.

```bash
# Save the notes once, then render them with the config's template or another one:
shipnotes --format=json
shipnotes render SHIPNOTES.json -o -
shipnotes render SHIPNOTES.json --template qa.jinja -o QA.md

# Read from stdin, and publish the result:
shipnotes --format=json -o - | jq '.' | shipnotes render - -o - | gh release create v1.2.0 -F -
```

- Relative paths start at the repository root. `--template -` reads the template from stdin.
- `render` checks the config as a run does, so with Jira on it needs the email and the token, although it never calls Jira.
- A key that the schema does not have is an error, so a typo is not lost in silence. `render` accepts documents of shipnotes 1 and 2.

## Breaking changes in 2.0

The config file, its keys, the flags, the `SHIPNOTES_*` variables, the shape of the JSON output and the exit codes are those of version 1. These parts changed:

- **Templates use `minijinja`,** not the Go template language. A Go template in `markdown.template` stops the run with an error. A config that `shipnotes init` of version 1 wrote can have one. Remove the key to use the built-in template, or write the template again.
- **Regexes use the Rust syntax.** `\w`, `\d`, `\s` and `\b` know all of Unicode, and a `[` inside a character class needs a backslash.
- **The config is stricter where version 1 ignored a mistake.** These are errors now: a second YAML document, a regex with a backspace (`"\b"` in double quotes), and a `null` as the name of a group or a project, as the value of an action or as a Jira field. In a list or a map in brackets over several lines, indent each line more than the key, with spaces and not with tabs. Only the closing bracket can be level with the key. `'yes'` in quotes is a text, not a Bool.
- **`generated_at` is in UTC,** not in local time.
- **An env file sets variables for shipnotes only.** The `git` command does not see them.
- **Long options need two dashes:** `--format`, not `-format`.
- **Console messages have new texts.**

## Development

`just check` runs every check. The first lines of the [`justfile`](justfile) name the tools that it needs. [`ARCHITECTURE.md`](ARCHITECTURE.md) explains the design, and [`CLAUDE.md`](CLAUDE.md) has the project rules.

shipnotes writes its own release notes: the text of every [GitHub release](https://github.com/alexander-danilenko/shipnotes/releases) since 1.0.0 comes from this repository's history and config.
