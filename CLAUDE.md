# shipnotes — Project Rules & Guide

This file tells Claude Code (and any human) how to work in this project.

## What this is

`shipnotes` generates release notes from git history, as Markdown or JSON. Routing rules in `.shipnotes.yml` put each commit into groups; with Jira enabled, each commit is also linked to its Jira tickets and their status.

It is a single static binary that runs anywhere Go is installed, with no virtual environment or package install step — the only thing it needs at runtime is the `git` command, plus network access to the Jira REST API when Jira is enabled.

> **Workflow-agnostic by design.** The Go code holds no notion of commit types, groups or "done" statuses: every opinion lives in the config. `groups` lists the sections and their order. `routing` is an ordered list of rules; each is a tree of conditions (`subject`, `body`, `already_shipped`, and the Jira-only `ticket_status_label`, `ticket_title`, `ticket_project_code`, `ticket_project_name` and `ticket_filter_match`) combined with `and`, `or` and `not`, plus actions (`add_group: <name>`, `fail: <reason>`, `skip`, `break`). Each condition is one file in `internal/domain/routing/conditions` plus one entry in its registry, which the config's one rule walk (`internal/infrastructure/config/rule_walk.go`) reads to check and build every rule. `preprocessors` lists the steps that rewrite commit text after routing (`github_markdown_links`, `jira_markdown_links`). A commit no routing rule groups still appears, under "Ungrouped", so nothing is silently hidden. A release gate turns the notes into a CI check: a rule's `fail: <reason>` action and the top-level `fail_on` list (`missing_tickets`, `ungrouped`) record gate failures, listed under `gate_failures` in the JSON; the notes are still written, and the exit code says what happened: `0` success, `1` any error, `2` the gate failed. A commit with a gate failure is never dropped by `skip`. Jira is opt-in (`jira.enabled`); `jira.filter.jql` optionally names the release's tickets: every ticket stays in the notes with `match_filter` saying whether the query returned it, a `ticket_filter_match: false` routing rule routes the commits carrying one it did not, and returned tickets no commit carries are listed under "Missing tickets". Already-shipped detection is evidence rather than opinion. When a fix is cherry-picked *out* to a release branch, git writes the `cherry picked from commit …` trailer on the **copy**, so shipnotes scans `git.shipped_ref` (default: the repository's default branch) for those trailers and flags any commit in the range they name. When the fix was applied to the release branch directly and the development branch merged in afterwards, both copies sit in one range, so shipnotes also pairs commits *within* the range, by an `-x` trailer naming another in-range commit or by an identical `git patch-id`. The result is per-commit evidence (`shipped_ref_trailer`, `x_trailer` or `patch_id`, naming the other commit), with an `already_shipped` flag derived from it that a routing rule's `already_shipped` condition may route. The JSON output also records every other decision a run makes, so a template never computes one: a `run` block (the range start and end, the shipped ref and where each came from), every rule under `rules` (keyed by its optional `name`, else `routing[<index>]`), each commit's `routed_by` steps, and the commits a `skip` dropped, under `skipped_commits`. Every default lives in one embedded file, `templates/default.config_template.yml`, which is always the lowest config layer; no Go code holds a default. It has no groups and no routing, so with no config file shipnotes still runs: it prints a notice pointing at `init` and lists every commit flat under `## Changelog`. `shipnotes init <template>` writes one of the config templates in `templates/` (`conventional`, `jira_simple`, `jira_conventional`, `example`; never `default`). `shipnotes render <notes.json | ->` renders a document that `--format=json` wrote (a file, or stdin) to Markdown with no git or Jira calls: gather once, then render it again with another template (`--template FILE`, else `markdown.template`, whose default is the built-in one) or after `jq` edited it. It decodes the input strictly (an unknown key is an error, a `$schema` pinned to another major version is refused) and loads the config over the default layer with all three gates, like a run, so with `jira.enabled` the Jira credentials are still required.

## Keep ARCHITECTURE.md in sync (mandatory)

[`ARCHITECTURE.md`](./ARCHITECTURE.md) (arc42-light) is the contract for this codebase's structure. **When a change crosses an architectural boundary, update `ARCHITECTURE.md` in the same change** — it's part of the task, not a follow-up. Boundary-crossing means: adding/removing/renaming/moving a package; changing a **port** (a `*.port.go` interface in `internal/domain/*` or `internal/application`) or its adapter; changing the flow in `application/generate_notes.service.go`, `cli/cli.controller.go` or the wiring in `cli/app.module.go`; changing runtime/build/config (env vars, `.env`, remote inference); changing `go.mod` deps; changing the output contract (template or golden files); or recording a design decision.

`ARCHITECTURE.md` §12 maps each change to the exact section to edit. Keep edits surgical. Cosmetic edits (local renames, typos, intra-package refactors) need none.

- **Record every architecture decision (ADR) in `ARCHITECTURE.md` §9.** A decision made in a ticket, plan, review or conversation that shapes structure, a contract or a trade-off gets a row there in the same change: the decision and its rationale, including the options rejected. A ticket comment or a plan is not the record; §9 is.
- **Every diagram in `ARCHITECTURE.md` is Mermaid** (a ` ```mermaid ` fence, which GitHub renders). Never add a text or ASCII-art diagram there; replace one you find.
- **Keep the sequence diagram in `ARCHITECTURE.md` §6 current.** It shows the layers, the key components and the actions of one run at a glance. When a change adds, removes or renames a component on it, or changes a step, its order or which component performs it, update the diagram in the same change. Keep it high level: one participant per component, one arrow per action, no internal helpers.

## Keep the JSON schemas and the code in sync (mandatory)

The two JSON Schemas are contracts, and each has a Go twin. **A change to either side updates the other in the same change**, never as a follow-up:

- `schema/shipnotes.schema.json` ↔ the config structs (`internal/infrastructure/config/*.dto.go`, rooted at `config.dto.go`), plus `templates/default.config_template.yml`. A new, renamed or removed key, a changed type, default or allowed value changes all of them; a default changes only in the default file and the schema's `default`, never in Go.
- `schema/shipnotes-output.schema.json` ↔ the `notes` model (`internal/domain/notes/*.dto.go`, rooted at `release_notes.dto.go`; its JSON tags) and the JSON golden files. A new, renamed or removed field changes the model, the schema (`properties` and `required`) and the goldens.

`config/schema_sync_test.go` and `jsonoutput/schema_sync_test.go` catch drift in key names and required lists only; types, descriptions and defaults are kept in step by hand.

## Keep the user documentation in sync (mandatory)

The pages in `website/docs/` describe what the tool does today. **A change to anything a user can see or do updates its page in the same change**, never as a follow-up. If the code and a page disagree, find out which one is wrong and fix it; do not leave both.

| When you change… | Update |
|---|---|
| A config key, its default or its allowed values | `config-keys.md`, and the page that explains the key |
| A command, an option or an exit code | `cli.md`, and the page that explains it |
| A key in the JSON output | `json-output.md` |
| A routing condition or action | `routing.md`, or `jira.md` for a `ticket_*` condition |
| A config template or a Markdown template | `quickstart.md`, `template-examples.md` |
| The Markdown output, a message or an error that a page shows | Every page that shows it: run the example again and copy the real output |
| A term, or its meaning | `terms.md` and `CONCEPTS.md` |
| What the tool can do, or how it is installed | `README.md` and the home page (`website/src/pages/index.js`) |

- Before you finish, search for the old name or behavior: `rg '<old name>' website/docs website/src README.md`.
- Removing a feature removes its documentation too.
- Only `template-examples.md` is checked by a test (`internal/cli/website_examples_test.go`). Everything else is kept true by hand.
- A change that no user can notice (a refactor, a test, an internal rename) needs no documentation change.

## Keep package READMEs in sync (mandatory)

Every package and every layer folder under `internal/` (`application`, `cli`, `domain`, `infrastructure` and each package inside them) has a `README.md`, so a reader can orient in a folder without opening its files. **A change that adds, removes, renames or re-roles a file or sub-folder updates that folder's `README.md` in the same change.** A README holds:

- `# <package> — <what it is>`, then a short paragraph: what the package is for and what it does, in plain English for a reader who has never written Go.
- `## File map`: a ` ```text ` block listing every entry in the folder (tests and sub-folders included, the README itself excluded), grouped by role. A group name sits on its own unindented line; each entry is indented two spaces, then its name, then a one-line description. Groups follow the role order of "File naming": Module, Controller, Services, Entities, Conditions, Ports, Adapters, Mappers, DTOs, Enums, Errors, Helpers (plain-named `.go` files), Package doc (`doc.go`), Folders (sub-folders, written `name/`), Other, Tests. Leave out empty groups.

A layer folder holding only packages (`domain/`, `infrastructure/`) lists them under Folders. A folder of assets alone needs no README; its parent lists it. `readme_sync_test.go` fails when a README is missing, or when its File map misses an entry, lists one that no longer exists, or puts one under the wrong group; descriptions are kept true by hand.

## Keep the JSON output index-rich (mandatory)

A Markdown template (`markdown.template`) reads exactly the `--format=json` document and nothing else, so **anything a template could need must be in the JSON**: a user must be able to iterate over anything and reference anything without computing it.

- Every map has an `*_order` list beside it, and every cross-reference is a key that resolves in a top-level map (a commit's `tickets`, a ticket's `commits` and `project`, a group's `commits` and its own `tickets` index).
- Every link is a complete URL on the object it belongs to (`url` on commits, tickets and pull requests), never a base URL a template must join with a key.
- A value a renderer or template would otherwise derive (a grouping, a link, a date, a list of commits in no group) is added to the `notes` model, its JSON schema and the goldens — never computed only inside a renderer. Renderers compute nothing.

## Writing templates (mandatory)

Markdown templates are written in [minijinja](https://docs.rs/minijinja/latest/minijinja/syntax/) (Jinja2 syntax). Every one this project ships or documents (the built-in template, each `markdown.template` in `templates/`, and the examples in docs) is written for a reader who has never used a template language:

- Name every variable in full. A collection is plural (`commits`, `tickets`), an item is the singular of its collection: `for commit_hash in commits_order`, `for ticket_key in missing_tickets`, `for group_name in groups_order`. Never `t`, `c`, `i`, `item` or `this`.
- Give a looked-up object its own variable (`{%- set commit = commits[commit_hash] %}`) rather than writing the lookup inside an output line.
- Put each block tag (`{% ... %}`) on its own line and trim with `{%-` / `-%}`, so the blank lines in the output are visible in the template. A line used in several places is one `macro`.
- Use only minijinja's own [filters](https://docs.rs/minijinja/latest/minijinja/filters/), [tests](https://docs.rs/minijinja/latest/minijinja/tests/) and [functions](https://docs.rs/minijinja/latest/minijinja/functions/). A new one needs the same justification as a new dependency.

## Guiding principles (read before changing anything)

1. **Optimize for the reader, not the writer.** This code is meant to be understood by people who have *never written Go*. Prefer a few extra lines of obvious code over one clever line. Every exported type and function has a doc comment that says what it does in plain English.
2. **Use the standard library as hard as possible.** This project has **two external dependencies**. `gopkg.in/yaml.v3` reads the YAML config file: comments and editor schema support matter for a hand-edited config, and the standard library has no YAML parser. `github.com/mitsuhiko/minijinja/minijinja-go/v3` renders the Markdown templates: people who do not know Go write them, and `text/template` is hard for them to read. Every other capability is built on a Go built-in:

   | Need | Go standard library |
   |------|---------------------|
   | HTTP requests | `net/http` |
   | URL / email validation | `net/url`, `net/mail` |
   | `.env` parsing | a tiny hand-written parser (`internal/infrastructure/config/dotenv.go`) |
   | colored output | a small ANSI helper (`internal/infrastructure/terminal`) |
   | CLI flags | `flag` |

   Adding a dependency requires a real justification. Beyond the Go toolchain the project uses only dev-only tooling that never ships in the binary: `golangci-lint` (Go linter), `markdownlint-cli2` (Markdown linter, run via `npx`, needs Node) and Docusaurus (the documentation website in `website/`, needs Node).
3. **The output is a stable contract.** The exact Markdown the tool produces is locked by golden-file tests (below). If you change rendering, regenerate the golden files and explain why in the commit — a rendering change should always be a deliberate, reviewed diff, never an accident.
4. **Always reach for idiomatic Go.** In every aspect of Go development and the Go ecosystem — package and file layout, naming, error handling, interfaces, concurrency, generics, table-driven tests, build tooling, and module management — propose and write the approach an experienced Go author would recognize as idiomatic. Follow [Effective Go](https://go.dev/doc/effective_go), the [Go Code Review Comments](https://go.dev/wiki/CodeReviewComments), and the conventions of the standard library; let `gofmt`/`gofumpt`, `go vet`, and `golangci-lint` be the arbiters. When more than one idiomatic option exists, recommend the one that best serves principle 1 (the non-Go reader) and explain the trade-off rather than silently picking the cleverest form. Reject non-idiomatic patterns even when they would technically work.

## How to run, build, and test

All commands run from this directory (`shipnotes/`).

```bash
go run . [<ref>] [options]         # Run without building a binary
go build -o shipnotes .        # Build a standalone binary
go test ./...                      # Run all tests
go vet ./...                       # Built-in static checks
golangci-lint run ./...            # Full strict lint (must report 0 issues)
gofmt -l .                         # List unformatted files (should be empty)
```

Before considering any task complete, **all of these must pass**: `go build`, `go vet`, `go test ./...`, and `golangci-lint run ./...` with zero issues.

### Using the tool

```bash
shipnotes init conventional          # write a template as .shipnotes.yml in the repo root (once)
shipnotes render SHIPNOTES.json -o - # render a saved --format=json document again, no git or Jira (--template FILE, or - for stdin)
shipnotes [<ref>] \
  -o SHIPNOTES.md \                  # output file (default: SHIPNOTES.md, or SHIPNOTES.json); -o - writes to stdout, messages always go to stderr
  --format markdown \                # markdown (default, via markdown.template) or json
  --repo-dir /path/to/repo \         # git repo to read; its root holds the config (default: auto-detected)
  --jira.filter.jql="fixVersion = earliestUnreleasedVersion(PROJ)"   # any config key, as --<dotted.key>=<value>
```

`<ref>` is the range start (exclusive): a hash, `HEAD~N`, or a branch or tag name. Without it, the range starts at `git.last_ref`, then at the newest tag on `git.remote` that `HEAD` already contains. `init` or `render` must be the first argument.

Every config key is documented, with its default, in `templates/default.config_template.yml`; keep it complete when a key changes. That file is embedded in the binary and is always the lowest layer: its uncommented keys are the defaults. The configuration is `.shipnotes.yml` (or `.yaml`) in the repository root, with an optional, uncommitted `.shipnotes.local.yml` merged over it: maps merge key by key, and a higher layer's scalars and lists replace the lower one's whole (an empty section, such as `markdown:` with every key commented out, sets nothing). Any key can be overridden for one run, lowest to highest precedence: default file, main file, local file, environment variable, flag. The env name is `SHIPNOTES_` plus the key in upper snake case (`SHIPNOTES_JIRA_FILTER_JQL`); the env files listed in `env_files` (default `[.env]`; relative to the config file's folder, `~/` for home, missing files skipped) are loaded into the environment, the first file to set a variable winning, and a real environment variable wins over all of them. A string value that is wholly `$NAME` or `${NAME}` is replaced by that variable at gate 3, after the env files load (`config/envref.go`), so a project can reuse a variable its `.env` already has; an unset one is an error. The flag is the dotted key, always written with `=` (`--jira.filter.jql=...`). A list key takes a JSON array: `=` replaces the list, `+=` appends and `^=` prepends (env suffixes `__APPEND` / `__PREPEND`). The config is validated at three gates — default + main file, + local, and with every override — and each problem names its gate, key and source (file and line, `built-in default (default.config_template.yml:LINE)`, env var, or flag). `schema/shipnotes.schema.json` gives editors autocomplete; the `$schema` comment `init` writes points at it.

With `jira.enabled: true`, `jira.base_url`, `jira.email` and `jira.token` are required. Keep the email and token in an env file (as `SHIPNOTES_JIRA_*`, or referenced as `token: ${JIRA_API_TOKEN}`) or `.shipnotes.local.yml`; a plain token in the committed `.shipnotes.yml` warns, a reference does not.

`github.repo` is the GitHub repository used to build commit and pull-request links; it accepts a URL, an SSH remote, or the `org/repo` shorthand, and is **inferred from the repository's git remote** when left unset. `internal/infrastructure/git/remote.go` reads `origin` (then `upstream`), parses the org and repo out of the remote URL, and builds `https://<host>/<org>/<repo>` (`ParseGithubSpec` does the same for an explicit value, assuming `github.com` for the bare `org/repo` form). A custom SSH host alias (e.g. `git@github-work:org/repo.git` from `~/.ssh/config`) is resolved to its real hostname via `ssh -G`. The GitHub repository is optional: the cli's resolver (`cli/resolver.service.go`) warns and continues — omitting the links — when none resolves, and warns when the host is not `github.com`; an explicit value that cannot be parsed is fatal. The opt-in `github_markdown_links` preprocessor rewrites each commit's `topic` and `body` so that `(#123)` and short hashes become Markdown links, only for pull requests (`git ls-remote` of `refs/pull/*/head`) and commits (contained in the GitHub remote's fetched branches) that exist; with it on, a missing or non-`github.com` repository is fatal. The opt-in `jira_markdown_links` preprocessor does the same for the ticket keys the commit's regexes found, linking each to its ticket's browse page with no existence check; it needs `jira.enabled`.

## Architecture

The architecture is documented in [`ARCHITECTURE.md`](./ARCHITECTURE.md) (arc42-light) — the single source of truth for the DDD / hexagonal layering (`cli → application → domain ← infrastructure`), the ports and their adapters, the runtime flow, and the design decisions. Read it before changing structure, and keep it in sync (see [Keep ARCHITECTURE.md in sync](#keep-architecturemd-in-sync-mandatory) above).

When reading the code, start at `internal/application/generate_notes.service.go` — the use case that orchestrates the whole flow through the ports. Each folder's `README.md` is the quick index for *where things live* (see "Where things live"); ARCHITECTURE.md explains *what and why*.

### Navigating the code

Prefer the **Go language server (`gopls`) via the LSP tool** when it is available — `goToDefinition`, `findReferences`, `documentSymbol`/`workspaceSymbol`, and `goToImplementation` (e.g. "which adapter implements this port?") are faster and more precise than text search across this small hexagonal codebase. It is optional: if `gopls` is not on `PATH`, fall back to `rg`/`fd`. Install it once with `go install golang.org/x/tools/gopls@latest` (it never ships in the binary — dev-only tooling, like `golangci-lint`).

## Where things live

Each folder under `internal/` has a `README.md` with what it is for and a File map of every file, grouped by role: read the README of the folder you are working in instead of listing it. `internal/` holds the four layers (`domain/`, `application/`, `infrastructure/`, `cli/`); the rest of the repository:

- `main.go`: thin entry point, calls `cli.Run`; `readme_sync_test.go` keeps every README's File map in step with its folder.
- `templates/`: the config templates `init` writes (`<name>.config_template.yml`; `example` is a worked demo), and `default.config_template.yml`, the embedded defaults and the full key reference, which `init` never writes.
- `schema/`: `shipnotes.schema.json` (config, for editors) and `shipnotes-output.schema.json` (the JSON output), each kept in step with its Go twin by a test.
- `testdata/`: test fixtures and golden output (see below).
- `website/`: the documentation website, a Docusaurus site; its pages are the Markdown files in `website/docs/` (see [Documentation website](#documentation-website)).
- `docs/solutions/`: documented solutions to past problems, by category, with YAML frontmatter; read them when working in an area they cover. `CONCEPTS.md` is the shared domain vocabulary.

## Documentation website

User documentation lives in `website/docs/`, not in `README.md`. The README holds only the pitch, a short example, the install steps, links to the pages and the development commands. [Keep the user documentation in sync](#keep-the-user-documentation-in-sync-mandatory) says when to update a page.

- [`website/CLAUDE.md`](./website/CLAUDE.md) says how to write, order and check the pages. Read it before you change anything under `website/`.
- `.github/workflows/website.yml` builds the site on pull requests and pushes to `master` that change it, and publishes it to GitHub Pages on a `v*` tag or a manual run.

## Plans vs. solutions

`docs/plans/` and `docs/brainstorms/` are gitignored scratch: a plan or brainstorm is useful only while its feature is being built, and it is not kept afterwards. Every lasting outcome goes through `/ce-compound` into `docs/solutions/` (or into `ARCHITECTURE.md`, `CONCEPTS.md`, a test, or a lint rule).

**A solution doc never references a plan or a brainstorm.** It will not exist for the next reader. Write the relevant point into the solution doc itself.

## The golden-file strategy

`testdata/cases/*.json` are sample inputs: each one is a `notes.ReleaseNotes` model under `notes`, links included. `testdata/golden/*.golden` are the **exact** Markdown the built-in template (`markdown.template` in `templates/default.config_template.yml`) produces for those inputs, `testdata/golden/*.json.golden` the exact JSON, and `testdata/golden/template_<name>.golden` the Markdown of each config template in `templates/` for the `tickets_across_groups` case. `internal/infrastructure/markdown/renderer.adapter_test.go`, `internal/infrastructure/jsonoutput/renderer.adapter_test.go` and `internal/cli/template_markdown_test.go` render them and assert the bytes match. This is how an unintended rendering change is caught.

To regenerate the golden files after an intentional template or model change:

```bash
go test ./internal/infrastructure/markdown ./internal/infrastructure/jsonoutput ./internal/cli -update
```

Then review the resulting diff before committing it — the diff *is* the record of what your change did to the output.

## Coding rules

- **Formatting:** `gofmt`/`gofumpt` decide formatting. Never hand-format.
- **File naming:** a file is named `<subject>.<role>.go`, where `<subject>` is the snake_case name of what it holds and the role says what kind of thing that is, so a reader from C#/.NET or NestJS can orient by file name. Folders stay feature packages inside the layers; the suffix, not the folder, carries the role (ARCHITECTURE.md §9). The roles:

  | Suffix | Holds |
  |---|---|
  | `.entity.go` | a domain type with rules (methods) |
  | `.dto.go` | a data carrier: fields only, plus (un)marshal hooks or `String` |
  | `.enum.go` | a named type whose values are constants |
  | `.port.go` | an interface (port); no `I` prefix |
  | `.service.go` | domain or use-case logic |
  | `.condition.go` | one routing condition |
  | `.adapter.go` | an infrastructure type implementing a port |
  | `.errors.go` | an error type |
  | `.mapper.go` | conversion between two layers' shapes |
  | `.controller.go` | the driving adapter (the cli entry) |
  | `.module.go` | the composition root |

  A file holding only helper functions keeps a plain name (`regex.go`, `dotenv.go`), and a package doc comment whose file has nothing else lives in `doc.go`. A test is named after the file it tests: `<subject>.<role>_test.go`, or `<subject>_<theme>.<role>_test.go` for a themed test of the same subject.
- **One type per file:** each file holds one named struct, interface or enum type, with its constructor, methods and file-private helpers. Exceptions: a small unexported helper type used only in one file stays there; unexported methods that serve only one service may live in a plain companion file named after the work (`release_notes_assembly.go`, like a C# partial class); compiled regexps and constants stay beside their only user.
- **Linting:** The linter is configured to be as strict as is practical (`.golangci.yml` enables *every* linter, then disables a documented few). Fix issues rather than adding `//nolint` — and when a `//nolint` is truly warranted, it must include a `// reason`.
- **Naming:** Files are lowercase, one clear responsibility each. Exported names (capitalized) are part of a package's public surface; keep them small.
- **Errors:** Return errors, don't panic (the exception is the embedded default config at startup, where a broken bundled file is a build-time bug). Handle errors with the early-return guard pattern. User-facing error text is intentionally descriptive prose.
- **No globals with state.** Package-level `var`s are only used for compiled regular expressions (immutable, shared, idiomatic).
- **Comments explain *why*,** not *what* the next line literally does. Assume the reader knows less Go than you; spell out non-obvious intent.

## Markdown & docs style

- **One line per paragraph — do not hard-wrap prose.** Write each paragraph as a single line and let editors soft-wrap it for display. This keeps diffs clean (an edit changes one line, not a whole reflowed block).
- A real line break inside a paragraph is only for genuine structure (list items, table rows, code blocks), never to fit a column width.
- The one-line-per-paragraph rule is a convention the linter cannot enforce, so follow it by hand. It does **not** apply to the byte-locked output files (`testdata/golden/*.golden`, and the `markdown.template` text in `templates/*.config_template.yml`) — never reflow those.
- **Lint and auto-format Markdown with `markdownlint-cli2`** (config: `.markdownlint-cli2.yaml`). After editing any `*.md`, run the fixer and leave it reporting zero errors:

  ```bash
  npx markdownlint-cli2 --fix   # auto-format, then report anything it can't fix
  npx markdownlint-cli2         # check only, no changes
  ```

  The config disables the line-length rule (`MD013`, to allow long single-line paragraphs) and table-padding rule (`MD060`), and skips generated/locked files (`.remember/`, `testdata/`). ASCII diagrams outside `ARCHITECTURE.md` use ` ```text ` fences; `ARCHITECTURE.md` uses Mermaid only.

## Go concepts for non-Go readers

- **Package:** a folder of `.go` files sharing a name. Code in `internal/` is private to this project.
- **Exported vs unexported:** Capitalized names (`Build`, `Commit`) are public; lowercase names (`parseCommit`) are private to their package.
- **`error` return:** Functions return an `error` as their last value; `nil` means success. Callers check `if err != nil { ... }`.
- **Interface for "any of several kinds":** `routing.Condition` is an interface with one method, `Holds`; each condition file returns its own type, and `All`, `Any` and `Not` hold other conditions. A `nil` `Rule.When` means "no condition": the rule matches every commit.
- **Struct tags:** the `` `json:"..."` `` text on struct fields maps Go field names to JSON keys. Ours intentionally match the Jira API (for the `jira` types) and the JSON output shape (for the `notes` model, which the golden-test fixtures in `testdata/cases` also use), so do not "tidy" them.
- **Template whitespace:** `{%-` trims spaces and newlines before a tag, and `-%}` trims after it. That is how the template controls exact blank lines. The golden tests will catch any mistake.

## Releases

A pushed `v*` tag is a release, and the tag is the one source of the [semver](https://semver.org) version. Go embeds it in the binary at build time, so `shipnotes --version` reports `1.2.0` for a build of `v1.2.0` and `dev` for any untagged build; no file in the repository holds a version.

- The author releases by tagging a commit on `master` by hand: `git tag v1.2.0 && git push origin v1.2.0`. Agents never create or push a `v*` tag. Commits and merges bump nothing.
- Choose the next version from the commits since the last tag: any `feat` → minor (`0.4.2` → `0.5.0`), otherwise patch (`0.4.0` → `0.4.1`), a breaking change (`!`) → major. A `v2` or later tag also needs the module path in `go.mod` to end in `/v2`, as Go requires; without it the build reports `dev`.
- The tag runs `.github/workflows/release.yml`: it runs the tests, then GoReleaser (`.goreleaser.yaml`) publishes the GitHub Release for that tag. Try the config locally with `goreleaser release --snapshot --clean`.
- The release body is written by shipnotes itself: `release.yml` runs `go run .` at the tagged commit with the committed `.shipnotes.yml`, from the previous `v*` tag, and passes the Markdown to GoReleaser with `--release-notes`. Every commit subject is therefore release copy. A commit under "Ungrouped" on a release page means `.shipnotes.yml` needs a group and a routing rule for its type, and a shipnotes failure stops the release before anything is published (the tag stays; delete and re-push it after the fix).

## Ticket management

Work is tracked in the GitHub Project linked to this repository. Each ticket is a GitHub issue on that board. Look the project up at run time rather than writing its number down: `gh repo view --json projectsV2 -q '.projectsV2.Nodes[] | "\(.number) \(.title)"'`.

- **Track everything in the ticket.** Record progress, tradeoffs and every decision made as comments on the ticket, as the work happens.
- **Respect the ticket's links.** Follow its parent, its references and, above all, its blockers.
- **Never start implementation on a blocked ticket.** A ticket is blocked while any blocker is in a status other than `In review` or `Done`.

The `Status` field moves through these values, in order:

| Status | Meaning |
|--------|---------|
| `Backlog` | An idea: a brief explanation, a few lines of intent, or (preferably) the brief high-level plan from a `/ce-brainstorm` or `/grill-me` session. |
| `Ready to start` | Ready to start: usually a full, detailed implementation plan with every tradeoff resolved and every decision made. |
| `In progress` | Implementation has started: `/ce-work`, `/lfg`, or any other work that changes the code. Move the ticket here when it starts. |
| `In review` | Waiting for a human review. Do not babysit the PR: no `ce-babysit-pr`, no CI or review watch. A `/afg` run's own wait for `ci.yml` before it merges its PR is not babysitting. |
| `Done` | The ticket's work landed on `master`, pushed directly or through a PR. |

Once a `Done` ticket's work is released (a `v*` tag holds it), archive the ticket's item on the project board: `gh project item-archive <number> --owner <owner> --id <item-id>`. Archiving hides the item from the board and keeps the issue.

## Git conventions

- **Conventional Commits.** Write every commit message as `type(scope): description`. Scope the type with the package or area touched when it helps, e.g. `feat(gitlog): …`, `fix(config): …`, `feat(cli): …`.
- **Commit and push only when asked.** Agents commit only when explicitly asked, and never push without being asked. A `/afg` run counts as asking, within its saved settings. Never force-push.
- **Name the files.** Stage and commit files by name; never `git add -A` or `git add .`.
- **No AI or tool attribution** in commits, PR descriptions or issues: no `Co-Authored-By` lines for a model, no badges, no "Generated with" footers.

### Branches

- **`master` is the only long-lived branch and the default branch.** Never force-push it, delete it, or remove a commit from it: a ruleset blocks force-pushes and deletion.
- **Work can go straight to `master`; a PR is optional.** Commit on `master`, or fast-forward it to a feature branch, and push. Run the checks in "How to run, build, and test" first, because CI runs only after the push.
- **When a PR is used**, one that a human opens, or `lfg` or `ce-work` outside a `/afg` run, is a draft (`gh pr create --draft --base master`) and the owner merges it. A `/afg` run opens its PR ready for review, only after a `ce-code-review` receipt with no unresolved P0/P1 findings, linked in the PR body. A PR merges into `master` with a merge commit, which keeps each of its commits, because every commit subject is release copy.
- **A `Closes #N` line closes its ticket** when it reaches `master`, in a PR body or in the message of a pushed commit.
- **Every push to `master` and every PR runs `.github/workflows/ci.yml`** (`golangci-lint` and `go test ./...` as parallel jobs, the tests' coverage uploaded to Codecov).
- **A push or a merge to `master` publishes nothing**; only a pushed `v*` tag releases (see [Releases](#releases)) and publishes the website, which a manual run of `website.yml` can also do. A `/afg` run merges only the PRs it opened, through its own script and within its saved settings, after `ci.yml` passes in that run; red or unfinished CI parks the PR. It resolves a conflict with `master` by merging `master` into the branch (never a rebase, which needs a force-push), re-running its checks and waiting for CI again; it parks the PR when the checks fail or the conflict touches a judged file. Any other agent pushes or merges to `master` only when the user asks.
