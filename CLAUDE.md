# shipnotes — Project Rules & Guide

This file tells Claude Code (and any human) how to work in this project.

## What this is

`shipnotes` generates release notes from git history, as Markdown or JSON. Routing rules in `.shipnotes.yml` sort each commit into groups; with Jira enabled, each commit is also linked to its Jira tickets and their status.

It is a single static binary that runs anywhere Go is installed, with no virtual environment or package install step — the only thing it needs at runtime is the `git` command, plus network access to the Jira REST API when Jira is enabled.

> **Workflow-agnostic by design.** The Go code holds no notion of commit types, groups or "done" statuses: every opinion lives in the config. `groups` lists the sections and their order. `routing` is an ordered list of rules; each is a tree of conditions (`subject`, `body`, `already_shipped`, and the Jira-only `ticket_status_label`, `ticket_title`, `ticket_project_code`, `ticket_project_name` and `ticket_filter_match`) combined with `and`, `or` and `not`, plus actions (`add_group: <name>`, `skip`, `break`). Each condition is one file in `internal/domain/routing/conditions` plus one entry in its registry, which the config's one rule walk (`internal/infrastructure/config/rule_walk.go`) reads to check and build every rule. `preprocessors` lists the steps that rewrite commit text after routing (`github_markdown_links`, `jira_markdown_links`). A commit no routing rule groups still appears, under "Ungrouped", so nothing is silently hidden. Jira is opt-in (`jira.enabled`); `jira.filter.jql` optionally names the release's tickets: every ticket stays in the notes with `match_filter` saying whether the query returned it, a `ticket_filter_match: false` routing rule routes the commits carrying one it did not, and returned tickets no commit carries are listed under "Missing tickets". Already-shipped detection is evidence rather than opinion. When a fix is cherry-picked *out* to a release branch, git writes the `cherry picked from commit …` trailer on the **copy**, so shipnotes scans `git.shipped_ref` (default: the repository's default branch) for those trailers and flags any commit in the range they name. When the fix was applied to the release branch directly and the development branch merged in afterwards, both copies sit in one range, so shipnotes also pairs commits *within* the range, by an `-x` trailer naming another in-range commit or by an identical `git patch-id`. The result is only a per-commit flag that a routing rule's `already_shipped` condition may route. `shipnotes init <template>` writes one of the config templates in `templates/` (`conventional`, `jira_simple`, `jira_conventional`, `example`); with no config file, shipnotes stops and points at `init`.

## Keep ARCHITECTURE.md in sync (mandatory)

[`ARCHITECTURE.md`](./ARCHITECTURE.md) (arc42-light) is the contract for this codebase's structure. **When a change crosses an architectural boundary, update `ARCHITECTURE.md` in the same change** — it's part of the task, not a follow-up. Boundary-crossing means: adding/removing/renaming/moving a package; changing a **port** (a `*.port.go` interface in `internal/domain/*` or `internal/application`) or its adapter; changing the flow in `application/generate_notes.service.go`, `cli/cli.controller.go` or the wiring in `cli/app.module.go`; changing runtime/build/config (env vars, `.env`, remote inference); changing `go.mod` deps; changing the output contract (template or golden files); or recording a design decision.

`ARCHITECTURE.md` §12 maps each change to the exact section to edit. Keep edits surgical. Cosmetic edits (local renames, typos, intra-package refactors) need none.

- **Record every architecture decision (ADR) in `ARCHITECTURE.md` §9.** A decision made in a ticket, plan, review or conversation that shapes structure, a contract or a trade-off gets a row there in the same change: the decision and its rationale, including the options rejected. A ticket comment or a plan is not the record; §9 is.
- **Every diagram in `ARCHITECTURE.md` is Mermaid** (a ` ```mermaid ` fence, which GitHub renders). Never add a text or ASCII-art diagram there; replace one you find.
- **Keep the sequence diagram in `ARCHITECTURE.md` §6 current.** It shows the layers, the key components and the actions of one run at a glance. When a change adds, removes or renames a component on it, or changes a step, its order or which component performs it, update the diagram in the same change. Keep it high level: one participant per component, one arrow per action, no internal helpers.

## Keep the JSON schemas and the code in sync (mandatory)

The two JSON Schemas are contracts, and each has a Go twin. **A change to either side updates the other in the same change**, never as a follow-up:

- `schema/shipnotes.schema.json` ↔ the config structs (`internal/infrastructure/config/*.dto.go`, rooted at `config.dto.go`), plus `templates/example.config_template.yml`. A new, renamed or removed key, a changed type, default or allowed value changes all of them.
- `schema/shipnotes-output.schema.json` ↔ the `notes` model (`internal/domain/notes/*.dto.go`, rooted at `release_notes.dto.go`; its JSON tags) and the JSON golden files. A new, renamed or removed field changes the model, the schema (`properties` and `required`) and the goldens.

`config/schema_sync_test.go` and `jsonoutput/schema_sync_test.go` catch drift in key names and required lists only; types, descriptions and defaults are kept in step by hand.

## Keep package READMEs in sync (mandatory)

Every package and every layer folder under `internal/` (`application`, `cli`, `domain`, `infrastructure` and each package inside them) has a `README.md`, so a reader can orient in a folder without opening its files. **A change that adds, removes, renames or re-roles a file or sub-folder updates that folder's `README.md` in the same change.** A README holds:

- `# <package> — <what it is>`, then a short paragraph: what the package is for and what it does, in plain English for a reader who has never written Go.
- `## File map`: a ` ```text ` block listing every entry in the folder (tests and sub-folders included, the README itself excluded), grouped by role. A group name sits on its own unindented line; each entry is indented two spaces, then its name, then a one-line description. Groups follow the role order of "File naming": Module, Controller, Services, Entities, Conditions, Ports, Adapters, Mappers, DTOs, Enums, Errors, Helpers (plain-named `.go` files), Package doc (`doc.go`), Folders (sub-folders, written `name/`), Other, Tests. Leave out empty groups.

A layer folder holding only packages (`domain/`, `infrastructure/`) lists them under Folders. A folder of assets alone, such as `markdown/templates/`, needs no README; its parent lists it. `readme_sync_test.go` fails when a README is missing, or when its File map misses an entry, lists one that no longer exists, or puts one under the wrong group; descriptions are kept true by hand.

## Keep the JSON output index-rich (mandatory)

A Markdown template (`markdown.template`) reads exactly the `--format=json` document and nothing else, so **anything a template could need must be in the JSON**: a user must be able to iterate over anything and reference anything without computing it.

- Every map has an `*_order` list beside it, and every cross-reference is a key that resolves in a top-level map (a commit's `tickets`, a ticket's `commits` and `project`, a group's `commits` and its own `tickets` index).
- Every link is a complete URL on the object it belongs to (`url` on commits, tickets and pull requests), never a base URL a template must join with a key.
- A value a renderer or template would otherwise derive (a grouping, a link, a date, a list of commits in no group) is added to the `notes` model, its JSON schema and the goldens — never computed only inside a renderer. Renderers compute nothing.

## Writing templates (mandatory)

Every Go `text/template` this project ships or documents — the built-in Markdown template, the `markdown.template` in `templates/`, and examples in docs — is written for a reader who has never used Go templates:

- Name every variable in full. A collection is plural (`$commits`, `$tickets`), an item is the singular of its collection: `range $commit_hash := .commits_order`, `range $ticket_key := .missing_tickets`, `range $group_name := .groups_order`. Never `$t`, `$c`, `$i`, `$item`, `$this`, and never a bare `.` as the loop item: every `range` binds a named variable.
- Give a looked-up object its own variable (`{{ $commit := index $.commits $commit_hash }}`) rather than nesting `(index …)` inside an output line.
- Put each action on its own line and trim with `{{-` / `-}}`, so the blank lines in the output are visible in the template. A line used in several places is one `define` block.
- Use only Go's own functions plus `join`. A new template function needs the same justification as a new dependency.

## Guiding principles (read before changing anything)

1. **Optimize for the reader, not the writer.** This code is meant to be understood by people who have *never written Go*. Prefer a few extra lines of obvious code over one clever line. Every exported type and function has a doc comment that says what it does in plain English.
2. **Use the standard library as hard as possible.** This project has **one external dependency**, `gopkg.in/yaml.v3`, which reads the YAML config file: comments and editor schema support matter for a hand-edited config, and the standard library has no YAML parser. Every other capability is built on a Go built-in:

   | Need | Go standard library |
   |------|---------------------|
   | templating | `text/template` |
   | HTTP requests | `net/http` |
   | URL / email validation | `net/url`, `net/mail` |
   | `.env` parsing | a tiny hand-written parser (`internal/infrastructure/config/dotenv.go`) |
   | colored output | a small ANSI helper (`internal/infrastructure/terminal`) |
   | CLI flags | `flag` |

   Adding a dependency requires a real justification. Beyond the Go toolchain the project uses only dev-only tooling that never ships in the binary: `golangci-lint` (Go linter) and `markdownlint-cli2` (Markdown linter, run via `npx`, needs Node).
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
shipnotes [<ref>] \
  -o SHIPNOTES.md \                  # output file (default: SHIPNOTES.md, or SHIPNOTES.json)
  --format markdown \                # markdown (default, via markdown.template) or json
  --repo-dir /path/to/repo \         # git repo to read; its root holds the config (default: auto-detected)
  --jira.filter.jql="fixVersion = earliestUnreleasedVersion(PROJ)"   # any config key, as --<dotted.key>=<value>
```

`<ref>` is the range start (exclusive): a hash, `HEAD~N`, or a branch or tag name. Without it, the range starts at `git.last_ref`, then at the newest tag on `git.remote` that `HEAD` already contains. `init` must be the first argument.

Every config key is documented, with its default, in `templates/example.config_template.yml`; keep it complete when a key changes. The configuration is `.shipnotes.yml` (or `.yaml`) in the repository root, with an optional, uncommitted `.shipnotes.local.yml` merged over it: maps merge key by key, and the local file's scalars and lists replace the main file's whole. Any key can be overridden for one run, lowest to highest precedence: main file, local file, environment variable, flag. The env name is `SHIPNOTES_` plus the key in upper snake case (`SHIPNOTES_JIRA_FILTER_JQL`); the env files listed in `env_files` (default `[.env]`; relative to the config file's folder, `~/` for home, missing files skipped) are loaded into the environment, the first file to set a variable winning, and a real environment variable wins over all of them. A string value that is wholly `$NAME` or `${NAME}` is replaced by that variable at gate 3, after the env files load (`config/envref.go`), so a project can reuse a variable its `.env` already has; an unset one is an error. The flag is the dotted key, always written with `=` (`--jira.filter.jql=...`). A list key takes a JSON array: `=` replaces the list, `+=` appends and `^=` prepends (env suffixes `__APPEND` / `__PREPEND`). The config is validated at three gates — the main file alone, main + local, and with every override — and each problem names its gate, key and source (file and line, env var, or flag). `schema/shipnotes.schema.json` gives editors autocomplete; the `$schema` comment `init` writes points at it.

With `jira.enabled: true`, `jira.base_url`, `jira.email` and `jira.token` are required. Keep the email and token in an env file (as `SHIPNOTES_JIRA_*`, or referenced as `token: ${JIRA_API_TOKEN}`) or `.shipnotes.local.yml`; a plain token in the committed `.shipnotes.yml` warns, a reference does not.

`github.repo` is the GitHub repository used to build commit and pull-request links; it accepts a URL, an SSH remote, or the `org/repo` shorthand, and is **inferred from the repository's git remote** when left unset. `internal/infrastructure/git/remote.go` reads `origin` (then `upstream`), parses the org and repo out of the remote URL, and builds `https://<host>/<org>/<repo>` (`ParseGithubSpec` does the same for an explicit value, assuming `github.com` for the bare `org/repo` form). A custom SSH host alias (e.g. `git@github-work:org/repo.git` from `~/.ssh/config`) is resolved to its real hostname via `ssh -G`. The GitHub repository is optional: the cli's resolver (`cli/resolver.service.go`) warns and continues — omitting the links — when none resolves, and warns when the host is not `github.com`; an explicit value that cannot be parsed is fatal. The opt-in `github_markdown_links` preprocessor rewrites each commit's `topic` and `body` so that `(#123)` and short hashes become Markdown links, only for pull requests (`git ls-remote` of `refs/pull/*/head`) and commits (contained in the GitHub remote's fetched branches) that exist; with it on, a missing or non-`github.com` repository is fatal. The opt-in `jira_markdown_links` preprocessor does the same for the ticket keys the commit's regexes found, linking each to its ticket's browse page with no existence check; it needs `jira.enabled`.

## Architecture

The architecture is documented in [`ARCHITECTURE.md`](./ARCHITECTURE.md) (arc42-light) — the single source of truth for the DDD / hexagonal layering (`cli → application → domain ← infrastructure`), the ports and their adapters, the runtime flow, and the design decisions. Read it before changing structure, and keep it in sync (see [Keep ARCHITECTURE.md in sync](#keep-architecturemd-in-sync-mandatory) above).

When reading the code, start at `internal/application/generate_notes.service.go` — the use case that orchestrates the whole flow through the ports. The file map below is the quick index for *where things live*; ARCHITECTURE.md explains *what and why*.

### Navigating the code

Prefer the **Go language server (`gopls`) via the LSP tool** when it is available — `goToDefinition`, `findReferences`, `documentSymbol`/`workspaceSymbol`, and `goToImplementation` (e.g. "which adapter implements this port?") are faster and more precise than text search across this small hexagonal codebase. It is optional: if `gopls` is not on `PATH`, fall back to `rg`/`fd`. Install it once with `go install golang.org/x/tools/gopls@latest` (it never ships in the binary — dev-only tooling, like `golangci-lint`).

## Directory map

```text
shipnotes/
├── main.go                          # Thin entry point: calls cli.Run.
├── readme_sync_test.go              # Keeps each internal/ README's File map in step with its folder.
├── CONCEPTS.md                      # Shared domain vocabulary (range, gates, already
│                                    #   shipped, shipped ref) — relevant when orienting
│                                    #   to the codebase or discussing domain concepts.
├── internal/                         # Files are <subject>.<role>.go: see "File naming" below.
│                                     #   Every package and layer has a README.md with its File map.
│   ├── domain/                       # THE CORE — entities + ports, no I/O.
│   │   ├── commit/   commit.entity.go       #   Commit entity + cherry-pick/revert-trailer rules.
│   │   │             repository.port.go     #   Port: read commits (Validate, Log).
│   │   ├── issue/    issue.entity.go        #   Issue entity.
│   │   │             provider.port.go       #   Port: load issues by key.
│   │   ├── notes/    release_notes.dto.go   #   The data model (+ group, commit, ticket, project,
│   │   │                                    #     pull_request, coordinates .dto.go).
│   │   │             builder.service.go     #   Domain service: commits + tickets + routing rules → model
│   │   │                                    #     (settings.dto.go; helpers in ordering.go and
│   │   │                                    #     release_notes_assembly.go).
│   │   │             resolved_ticket.go     #   Resolves each ticket once: project, title, filter, dates.
│   │   │             links.go               #   Commit, pull-request and ticket URLs; GitHub link rewriting.
│   │   │             github_index.port.go   #   Port: which pull requests and commits exist on GitHub.
│   │   │             renderer.port.go       #   Port: render the model to text.
│   │   ├── routing/  condition.port.go      #   Condition interface; all/any/not.condition.go combine.
│   │   │             commit.dto.go          #   The Commit/Ticket view a condition reads (+ ticket.dto.go).
│   │   │             rule.entity.go         #   Rule (a condition + actions: action.dto.go, action_kind.enum.go).
│   │   │             classify.service.go    #   Classify: ordered rules → a commit's groups or skip.
│   │   │             regex.go               #   /pattern/flags regex literals → Go regexp.
│   │   │   conditions/ registry.go          #   Registry: every leaf condition, one <key>.condition.go each.
│   │   └── report/   reporter.port.go       #   Port: progress messages.
│   ├── application/ generate_notes.service.go # Use case: orchestrates the whole flow via ports
│   │                                    #   (+ writer.port.go, issue_searcher.port.go, input/result DTOs).
│   ├── infrastructure/               # ADAPTERS — implement the ports.
│   │   ├── git/        repository.adapter.go    #   Runs `git`; validates refs; reads the release
│   │   │                                        #     branch's cherry-pick trailers (commit.Repository).
│   │   │               parser.go                #     Raw `git log` text → commit.Commit values.
│   │   │               remote.go                #     Infers/parses the GitHub base URL (remote or github.repo).
│   │   │               github_index.adapter.go  #   notes.GithubIndex via ls-remote and fetched branches.
│   │   ├── jira/       client.adapter.go        #   Jira REST API (issue.Provider + IssueSearcher).
│   │   │               issue.mapper.go          #     Jira JSON → issue.Issue; api_*.dto.go are the wire types.
│   │   │               api.errors.go            #     Friendly API error messages (+ network.errors.go).
│   │   ├── markdown/   renderer.adapter.go      #   Runs markdown.template on the JSON output (notes.Renderer).
│   │   │               parse.go                 #     ParseTemplate (+ join); also used by config validation.
│   │   │               templates/shipnotes.tmpl #     The built-in template.
│   │   ├── jsonoutput/ renderer.adapter.go      #   encoding/json render, with $schema (notes.Renderer).
│   │   ├── config/     config.dto.go            #   Config and its key structs (*.dto.go, *.enum.go).
│   │   │               file.go                  #     Reads + merges .shipnotes(.local).yml (gates 1-2).
│   │   │               override.go              #     Env + --dotted.key= overrides.
│   │   │               finalize.go              #     Gate 3; checker.service.go runs every gate's checks.
│   │   │               rule_walk.go             #     The one routing rule walk: checks and builds each rule.
│   │   │               env_files.go             #     LoadEnvFiles; dotenv.go reads one env file.
│   │   │               secret.go                #     Warns about a plain jira.token in the committed file.
│   │   ├── terminal/   console.adapter.go       #   Colored console output (report.Reporter).
│   │   └── fileoutput/ writer.adapter.go        #   Writes the output file (application.Writer).
│   └── cli/         cli.controller.go    # Interface layer: args → config → module → Run → exit code.
│                    app.module.go        #   Composition root: builds every adapter, wires the service.
│                    settings.mapper.go   #   config.Config → notes.Settings.
│                    args.go              #   Pre-scan of --<config.key>= overrides, fixed flags, usage.
│                    init.go              #   `shipnotes init <template>`: writes an embedded template.
│                    repo.go              #   Resolves the repository directory.
│                    resolver.service.go  #   Resolves the GitHub base URL, shipped ref and range
│                                         #     start; returns notices instead of printing.
│                    print_config_error.go #  Prints config-validation problems.
├── templates/                        # Config templates `init` writes (<name>.config_template.yml,
│                                     #   embedded by templates.go); example is the full key reference.
├── schema/shipnotes.schema.json      # Config JSON Schema for editors; a test keeps its
│                                     #   keys in step with the Go config structs.
├── schema/shipnotes-output.schema.json # JSON output schema; named in every output's
│                                     #   $schema; a test keeps it in step with the model.
├── testdata/                         # Test fixtures + golden output (see below).
└── docs/solutions/                   # Documented solutions to past problems (bugs,
                                      #   best practices, design patterns), organized by
                                      #   category with YAML frontmatter (module, tags,
                                      #   problem_type). Relevant when implementing or
                                      #   debugging in documented areas.
```

## Plans vs. solutions

`docs/plans/` and `docs/brainstorms/` are gitignored scratch: a plan or brainstorm is useful only while its feature is being built, and it is not kept afterwards. Every lasting outcome goes through `/ce-compound` into `docs/solutions/` (or into `ARCHITECTURE.md`, `CONCEPTS.md`, a test, or a lint rule).

**A solution doc never references a plan or a brainstorm.** It will not exist for the next reader. Write the relevant point into the solution doc itself.

## The golden-file strategy

`testdata/cases/*.json` are sample inputs: each one is a `notes.ReleaseNotes` model under `notes`, links included. `testdata/golden/*.golden` are the **exact** Markdown the built-in template produces for those inputs, `testdata/golden/*.json.golden` the exact JSON, and `testdata/golden/template_<name>.golden` the Markdown of each config template in `templates/` for the `tickets_across_groups` case. `internal/infrastructure/markdown/renderer.adapter_test.go`, `internal/infrastructure/jsonoutput/renderer.adapter_test.go` and `internal/cli/template_markdown_test.go` render them and assert the bytes match. This is how an unintended rendering change is caught.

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
- **Errors:** Return errors, don't panic (the one exception is `template.Must` at startup, where a broken bundled template is a build-time bug). Handle errors with the early-return guard pattern. User-facing error text is intentionally descriptive prose.
- **No globals with state.** Package-level `var`s are only used for compiled regular expressions and the parsed template (immutable, shared, idiomatic).
- **Comments explain *why*,** not *what* the next line literally does. Assume the reader knows less Go than you; spell out non-obvious intent.

## Markdown & docs style

- **One line per paragraph — do not hard-wrap prose.** Write each paragraph as a single line and let editors soft-wrap it for display. This keeps diffs clean (an edit changes one line, not a whole reflowed block).
- A real line break inside a paragraph is only for genuine structure (list items, table rows, code blocks), never to fit a column width.
- The one-line-per-paragraph rule is a convention the linter cannot enforce, so follow it by hand. It does **not** apply to the byte-locked output files (`internal/.../templates/*.tmpl`, `testdata/golden/*.golden`) — never reflow those.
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
- **`text/template` whitespace:** `{{-` trims spaces/newlines before a tag and `-}}` trims after. That is how the template controls exact blank lines — the golden tests will catch any mistake.

## Releases

`const version` in `main.go` holds the [semver](https://semver.org) version that `shipnotes --version` reports. It is the one source of the release version.

- A commit that changes what ships (non-test `.go` files, `go.mod`, the embedded template) bumps it in the same commit. Any other commit leaves it alone, since each bump publishes a release.
- While `develop` holds an unreleased version, a ticket does not bump it again: the next release ships that version.
- `feat` → minor (`0.4.2` → `0.5.0`). Every other type → patch (`0.4.0` → `0.4.1`). A breaking change (`!`) → major once past `1.0.0`.
- A bump reaching `master` (through the confirmed `develop` → `master` merge, see [Branches](#branches)) is a release: `.github/workflows/release.yml` runs the tests, tags `v<version>`, and GoReleaser (`.goreleaser.yaml`) publishes the GitHub Release. Never tag by hand. Try the config locally with `goreleaser release --snapshot --clean`.

## Ticket management

Work is tracked in the GitHub Project linked to this repository. Each ticket is a GitHub issue on that board. Look the project up at run time rather than writing its number down: `gh repo view --json projectsV2 -q '.projectsV2.Nodes[] | "\(.number) \(.title)"'`.

- **Track everything in the ticket.** Record progress, tradeoffs and every decision made as comments on the ticket, as the work happens.
- **Respect the ticket's links.** Follow its parent, its references and, above all, its blockers.
- **Never start implementation on a blocked ticket.** A ticket is blocked while any blocker is in a status other than `In review` or `Done`.

The `Status` field moves through these values, in order:

| Status | Meaning |
|--------|---------|
| `Backlog` | An idea: a brief explanation, a few lines of intent, or (preferably) the brief high-level plan from a `/ce-brainstorm` or `/grill-me` session. |
| `Ready` | Ready to start: usually a full, detailed implementation plan with every tradeoff resolved and every decision made. |
| `In progress` | Implementation has started: `/ce-work`, `/lfg`, or any other work that changes the code. Move the ticket here when it starts. |
| `In review` | Waiting for a human review. Do not babysit the PR: no `ce-babysit-pr`, no CI or review watch. |
| `Done` | The ticket's work landed on `develop`: its PR (or PRs) merged there, or its commits pushed there. |

When a release carrying a `Done` ticket reaches `master` (the confirmed `develop` → `master` merge), archive the ticket's item on the project board: `gh project item-archive <number> --owner <owner> --id <item-id>`. Archiving hides the item from the board and keeps the issue.

## Git conventions

- **Conventional Commits.** Write every commit message as `type(scope): description`. Scope the type with the package or area touched when it helps, e.g. `feat(gitlog): …`, `fix(config): …`, `feat(cli): …`.
- **Commit and push only when asked.** Agents commit only when explicitly asked, and never push without being asked. Never force-push.
- **Name the files.** Stage and commit files by name; never `git add -A` or `git add .`.
- **No AI or tool attribution** in commits, PR descriptions or issues: no `Co-Authored-By` lines for a model, no badges, no "Generated with" footers.

### Branches

- **All development happens on `develop`.** Branch every feature branch from `develop`.
- **Every PR from a feature branch targets `develop`** (`gh pr create --draft --base develop`), never `master`.
- **`develop` takes direct pushes or PRs.** No PR is required, but a ruleset blocks force-pushes and deleting the branch. A PR into `develop` is rebase-merged, keeping each commit; nothing enforces this, so choose rebase when merging.
- **`master` changes only through the `develop` → `master` release PR,** merged with a merge commit so `develop` stays an ancestor of `master`. A ruleset enforces this: no direct pushes, no force-pushes, no deletion.
- **`master` is the default branch,** so a `Closes #N` line closes its ticket only when the release reaches `master`, not when the PR lands on `develop`.
- **`develop` publishes nothing.** A push to `develop` or `master`, and every PR, runs `.github/workflows/ci.yml` (`golangci-lint` and `go test ./...` as parallel jobs, the tests' coverage uploaded to Codecov); only `release.yml`, on `master`, publishes.
- **Merging `develop` into `master` is a release.** It runs `.github/workflows/release.yml`, which tags and publishes. Do it only after the author explicitly confirms that merge, in the same conversation. Never merge, push to or open a PR into `master` on your own initiative.
