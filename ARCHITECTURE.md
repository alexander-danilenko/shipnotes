# Architecture — shipnotes

Format: **arc42 (light)** — a trimmed subset of the [arc42](https://arc42.org) template that keeps the sections worth maintaining for a small, single-binary tool and drops the ceremony.

> [!IMPORTANT]
> **This document is a living contract and must stay in sync with the code.** Any change that alters the structure described here — adding/removing/renaming a package, changing a port (interface) or adapter, changing the end-to-end flow, adding a dependency, or changing the runtime/deployment story — **must update this file in the same change**. See [§12 Keeping this document in sync](#12-keeping-this-document-in-sync) for the exact map of code → section. Cosmetic edits (renaming a local variable, fixing a typo, internal refactors that don't cross a package or port boundary) do not require an update.

---

## 1. Introduction and goals

`shipnotes` generates release notes from git history as Markdown or JSON. Commit parsers configured in `.shipnotes.yml` sort each commit into groups; when Jira is enabled, each commit is also linked to its Jira tickets and their status.

**Top quality goals (in priority order):**

| # | Goal | What it means in practice |
|---|------|---------------------------|
| 1 | **Readability for non-Go readers** | A few obvious lines beat one clever line. Every exported symbol has a plain-English doc comment. |
| 2 | **One runtime dependency** | One static binary; needs only the `git` command, plus network access to the Jira REST API when `jira.enabled` is on. The one external Go module is `gopkg.in/yaml.v3`, which reads the config file (see §9). |
| 3 | **Stable output contract** | The exact Markdown produced is locked by golden-file tests; rendering changes are deliberate, reviewed diffs. |
| 4 | **Workflow-agnostic** | The tool has no built-in notion of commit types, groups or "done" statuses. Every opinion lives in the config: the groups and their order, and the ordered commit parsers whose regex conditions (`subject`, `body`, `ticket_status_label`, their `*_not` forms, and `already_shipped`) add a commit to groups, `skip` it or `break`. Jira is opt-in (`jira.enabled`), and `jira.filter.jql` optionally limits the release to the tickets a query returns. Already-shipped detection reads git's own records (`cherry-pick -x` trailers on `git.shipped_ref`, and duplicate changes inside the range), so it states a fact about the repository, not a workflow preference; it only sets a per-commit flag that parsers may route. `shipnotes init <template>` writes one of the config templates (`templates/`). |

**Primary use case:** a developer runs `shipnotes` (or `shipnotes <ref>`) in a repository with a `.shipnotes.yml` and gets a `SHIPNOTES.md` laid out by the config's `markdown.template` (or, with `--format=json`, a `SHIPNOTES.json`) covering everything from the last release tag (or `<ref>`) to `HEAD`.

## 2. Constraints

- **Language/toolchain:** Go (see `go.mod` for the version). `gofmt`/`gofumpt`, `go vet`, and `golangci-lint` (all linters on, a documented few off) are the arbiters of style; they must report zero issues.
- **Standard library at runtime, plus `gopkg.in/yaml.v3`.** Each other capability maps to a Go built-in: templating → `text/template`, HTTP → `net/http`, URL/email validation → `net/url`/`net/mail`, CLI flags → `flag`. `.env` parsing and ANSI color are tiny hand-written helpers. YAML config parsing is the one capability the standard library lacks. Adding a dependency requires real justification.
- **No stateful globals.** Package-level `var`s only for compiled regexps and the parsed template (immutable, shared).
- **Errors, not panics** (the lone exception is `template.Must` at startup).

## 3. Context and scope

```text
            ┌──────────────────────────────────────────────┐
   user  ─▶ │                  shipnotes                    │ ─▶ SHIPNOTES.md
 (CLI args, │ (single binary; reads git, calls Jira REST    │    or SHIPNOTES.json
  config)   │  when jira.enabled)                           │
            └───────────────┬───────────────────┬──────────┘
                            │                   │
                      `git` command        Jira REST API
                     (local subprocess)     (network, read-only)
```

**External interfaces:**

| Partner | Direction | Via |
|---------|-----------|-----|
| The user | in: an optional `<ref>` + flags; out: a Markdown or JSON file + console progress | `flag` (after the config-override pre-scan), stdout |
| A git repository | in: refs, commit log | the `git` CLI as a subprocess |
| Jira (opt-in) | in: issue fields (summary, status, created, project) and JQL search results | Jira REST API, read-only, over HTTPS |
| Configuration | in: groups, commit parsers, Jira and git settings, an optional GitHub repo (inferable from the git remote) | `.shipnotes.yml` < `.shipnotes.local.yml` < env (`SHIPNOTES_*`, real env over the nearest `.env`) < `--<dotted.key>=` flags |

## 4. Solution strategy

- **DDD / hexagonal (ports-and-adapters).** A pure domain core surrounded by adapters. Dependencies point only inward: `cli → application → domain ← infrastructure`.
- **Ports are Go interfaces owned by inner layers; adapters are structs in `infrastructure`/`cli` that satisfy them.** This keeps the domain testable with fakes and free of I/O.
- **One composition root** (`internal/cli/cli.go`, `buildService`) is the single place that wires concrete adapters into the application service.
- **Golden-file tests** lock the rendered Markdown so output changes are deliberate.

## 5. Building block view

### Level 1 — layers

```text
cli  ──▶  application  ──▶  domain  ◀──  infrastructure
(driving adapter +         (entities + ports;     (adapters that
 composition root)          no I/O)                 implement the ports)
```

| Layer | Package(s) | Responsibility | May import |
|-------|-----------|----------------|------------|
| **domain** | `internal/domain/{commit,issue,notes,parser,report}` | Entities, domain rules, and the **ports** (interfaces) the core needs. | stdlib + other domain packages only |
| **application** | `internal/application` | Orchestrates the use case through ports. Owns the `Writer` and `IssueSearcher` ports. | domain |
| **infrastructure** | `internal/infrastructure/{git,jira,markdown,jsonoutput,config,terminal,fileoutput}` | Adapters implementing the ports (git, Jira, Markdown, JSON, config, terminal, file output). | domain |
| **cli** | `internal/cli` | Interface layer + composition root: parse args, build adapters, run, present. The only package that imports every layer. | all |

### Level 2 — ports and their adapters

| Port (interface) | Declared in | Adapter (implementation) |
|------------------|-------------|--------------------------|
| `commit.Repository` (`Validate`, `Log`) | `domain/commit/repository.go` | `infrastructure/git` (`repository.go`, `parser.go`) |
| `issue.Provider` (`LoadByKeys`) | `domain/issue/provider.go` | `infrastructure/jira` (`client.go`, `types.go`, `errors.go`) |
| `application.IssueSearcher` (`SearchByJQL`) | `application/app.go` | `infrastructure/jira` (`client.go`) |
| `notes.Renderer` (`Render`) | `domain/notes/renderer.go` | `infrastructure/jsonoutput` (`renderer.go`; writes `$schema` first); `infrastructure/markdown` (`renderer.go` + `parse.go` + `templates/shipnotes.tmpl`, the default output), which wraps the JSON renderer and runs the template on its decoded output |
| `report.Reporter` | `domain/report/reporter.go` | `infrastructure/terminal` (`terminal.go`) |
| `application.Writer` (`Write`) | `application/app.go` | `infrastructure/fileoutput` (`writer.go`) |

### Level 2 — domain internals

- **`notes.Builder`** (`domain/notes/builder.go`) — the domain service that turns the range's commits into the `notes.ReleaseNotes` model, following `notes.Settings` (ticket-key regexes, compiled parser rules, configured group and project order, filter group). It extracts ticket keys per commit with the configured subject regex (and body regex when set; a capture group, when present, is the key; keys are upper-cased). With no subject regex (Jira off) no commit has tickets and Jira is never called. It loads the range's tickets plus the filter's through `issue.Provider`, adds the filter group to any commit carrying a ticket outside the filter result *before* the parsers run (so `break` cannot hide it), runs `parser.Classify` per commit, drops skipped commits from every structure, then orders groups and projects (config order, then the rest alphabetically; empty ones left out) and tickets (creation date, unknown dates last, then key by number). `missing_tickets` are filter tickets no range commit carries, computed before any skip. Depends on `issue.Provider` and `report.Reporter`.
- **`notes` model** (`domain/notes/model.go`) — `ReleaseNotes` with `generated_at`, `repository_url`, `commits`/`commits_order`, `groups`/`groups_order` (each group an object with its `commits` and its own `tickets` index and `tickets_order`), `ungrouped`, `projects`/`projects_order`, `tickets`/`tickets_order` and `missing_tickets` (full ticket objects, not in `tickets`), cross-referenced by key; commits and tickets carry a complete `url`, and commits their `pull_requests`. Its JSON tags are the `schema/shipnotes-output.schema.json` shape and every list/map is non-nil so JSON shows `[]`/`{}`. It is index-rich on purpose: a Markdown template sees only this data. `Coordinates` (repo/Jira base URLs as a domain value object) reach the builder through `notes.Settings`, and `links.go` builds every URL from them.
- **`parser` engine** (`domain/parser/{regex,rule,engine}.go`) — the v2 commit-parser engine, which `notes.Builder` runs per commit. `ParseRegex` compiles the config's `/pattern/flags` notation (flags `i`, `m`, `s`) into a Go regexp and rejects anything else, including patterns RE2 cannot compile. `Classify` runs an ordered list of `Rule` values over one commit's subject, body, ticket statuses and already-shipped flag: a rule matches when every condition it sets holds (a positive list matches when any regex does, a `*Not` list when none does), then its actions add groups (no duplicates), `Break` stops later rules, and `Skip` drops the commit at once.
- **`commit` / `issue` entities** — `Commit` (no ticket or revert classification of its own — the builder and parsers decide those — with `ExtractCherryPickSources` for git's `cherry-pick -x` trailer, and an `IsAlreadyShipped` flag the git adapter fills because deciding it needs to look outside the single commit) and `Issue` (the loaded issue's key, title, status, project key and name, and creation date; the Jira adapter requests `summary,status,created,project`).

### Supporting infrastructure (non-port helpers)

- `infrastructure/git/remote.go` — `InferDefaultBranchRef` reads `refs/remotes/origin/HEAD` for the default `git.shipped_ref`; `NewestReachableTag` finds the default range start (the newest tag on the configured remote, `git ls-remote --tags --sort=-v:refname`, whose commit is an ancestor of `HEAD`, or `ErrNoRangeStart`); `InferRemoteBaseURL` derives the GitHub base URL from the git remote (`origin`, then `upstream`), resolving SSH host aliases via `ssh -G`; `ParseGithubSpec` turns an explicit `github.repo` value (a URL, an SSH remote, or the bare `org/repo` shorthand → `github.com`) into the same base URL.
- `infrastructure/config/{config.go,dotenv.go}` — `LoadDotEnv` reads the `.env` into the process environment (a real env var wins), so its values reach the config as env overrides (KTD10). Hand-written `.env` reader.
- `infrastructure/config/{types.go,file.go,merge.go}` — the config file. `LoadFiles` finds `.shipnotes.yml|yaml` and the optional `.shipnotes.local.yml|yaml` (both spellings of one file is an error; no main file is `ErrNotFound`), checks each file's keys and value types on its own so a problem names its file and line, merges the local file over the main one (maps key by key, arrays and scalars replaced whole), and decodes the result into `Config`. It runs validation gates 1 (main file alone) and 2 (main + local) and keeps the `yaml.Node` trees for gate 3.
- `infrastructure/config/{paths.go,override.go}` — env and flag overrides. `configKeys` reflects over `Config`'s yaml tags to list every overridable dotted path (a list is one key) and how its text is read: strings as-is, other scalars by YAML, lists as a JSON array. `EnvOverrides` reads `SHIPNOTES_<UPPER_SNAKE_PATH>` (plus `__PREPEND` / `__APPEND`) for known keys only, ignoring other `SHIPNOTES_*` vars; `FlagOverride` recognizes `--<dotted.path>[+|^]=<value>`. `applyOverrides` lays them over the merged tree in order (env, then flags: R7) without modifying it, `+=` / `^=` extending a list, checks each override's keys and types on its own, and reports each override it cannot apply with its source (`env NAME` or `flag --path=`, never the value).
- `infrastructure/config/secret.go` — `CommittedTokenWarning` flags a plain `jira.token` in the committed `.shipnotes.yml`. `jira.email` / `jira.token` are plain values, required at gate 3 when `jira.enabled` is true; they usually come from an env file.
- `infrastructure/config/config.go` + `dotenv.go` — `LoadEnvFiles` reads `env_files` (with overrides applied, default `[.env]`) and loads each file into the process environment: relative paths start at the main config file's folder, `~/` is home, a missing file is skipped, an unreadable one is an error. The first value set wins, and a real environment variable is never overwritten.
- `infrastructure/config/envref.go` — at gate 3, `Finalize` replaces every string value that is wholly `$NAME` or `${NAME}` with that environment variable (so a token can keep the name the project's `.env` already uses); an unset variable is a problem naming the key and its file line. Only whole values expand, so regexes and JQL with a `$` are untouched.
- `infrastructure/config/validate.go` — the three validation gates (KTD4). One rule set (`validateTree`: regex literals compile via `parser.ParseRegex` and are non-empty, every parser has an action, `add_group` has a name, `jira.filter.group` is set when `jira.filter.jql` is) runs on the main file (gate 1), main + local (gate 2) and the final tree (gate 3). Only gate 3 checks values a run requires: Jira base URL, subject regex and credentials when `jira.enabled` (the credential commands run only once everything else is valid, since they can prompt), and no `ticket_status_label*` condition when it is off. `Finalize` applies the overrides and runs gate 3. Every `Problem` names its gate, key path and source: the file and line that holds the node (merged trees share nodes, so a node still names its file), else the last override that set the key or one above it. A missing value points at the key that made it required. Validation stops at the first gate with problems and reports all of them; `cli/errors.go` prints them.

- `schema/shipnotes.schema.json` — the hand-written JSON Schema (draft 2020-12) of the config file, for editor autocomplete only: shipnotes never reads it at run time. `config/schema_sync_test.go` fails when its property paths and the Go config's keys differ in either direction (the `configKeys` registry, plus the fields of list items such as `git.commit_parsers[]`). `templates/example.config_template.yml` is the commented reference of every key.
- `schema/shipnotes-output.schema.json` — the hand-written JSON Schema of the JSON output. Every output file names it in `$schema`, pinned to the writing version's tag (`cli.outputSchemaURL`). `jsonoutput/schema_sync_test.go` fails when its properties or `required` lists differ from the `notes` model's JSON keys.

## 6. Runtime view

The end-to-end flow (start reading at `internal/application/app.go`, `Run`):

```text
args ─▶ load + validate config (3 gates) ─▶ resolve range start ─▶ git log
     ─▶ [Jira: JQL filter search, load tickets] ─▶ run commit parsers
     ─▶ build model ─▶ render Markdown or JSON ─▶ write file
```

Step by step:

1. **`cli.Run`** parses args (`args.go`): a leading `init` selects the subcommand, every `--<dotted.path>[+|^]=<value>` argument is taken out as a config override (`config.FlagOverride`), and the rest go to stdlib `flag` (`-o`, `--format`, `--repo-dir`, `-v/--version`; a removed v1 flag such as `--jql` is `flag`'s unknown-flag error). `--version` short-circuits, the repo dir is resolved, and `init <template>` writes the named embedded template (`templates/<name>.config_template.yml`, read through the root `templates` package; its `$schema` URL is re-pinned from `main` to this version's tag) to the repo root, refusing to overwrite and printing a `.gitignore` hint without editing it. A run sets up a signal-cancellable `context.Context`.
2. **`loadConfig`** runs `config.LoadFiles` on the repo root (gates 1–2; no file is `ErrNotFound`, which `cli/errors.go` turns into a hint to run `shipnotes init`), warns via `CommittedTokenWarning`, loads the env files (`config.LoadEnvFiles`, which reads `env_files` with the overrides applied), then `config.Finalize` with the env overrides followed by the flag overrides (gate 3, so a flag wins).
3. **`buildService`** (composition root) compiles the config into `notes.Settings` (`builderSettings`/`ruleFrom`; the ticket regexes, projects and filter group only when Jira is on), resolves the GitHub base URL (`github.repo`, else the inferred git remote; unparseable is fatal, none warns), the shipped ref (`git.shipped_ref`, else the inferred `origin/HEAD`, printed; none turns the gate off) and the range start (the positional `<ref>`, else `git.last_ref`, else the hash of `git.NewestReachableTag`). It builds the Jira client only when `jira.enabled` (provider and searcher stay nil otherwise, so no request is made), picks `markdown.New(cfg.Markdown.Template, jsonRenderer)` (default) or the `jsonoutput.New(outputSchemaURL(version))` renderer itself by `--format`, passes the coordinates and `time.Now()` to the builder, and wires everything into `application.Service`.
4. The JQL passed to the use case is `jira.filter.jql` when Jira is on, else empty. The default output is `SHIPNOTES.md`, or `SHIPNOTES.json` with `--format=json`.
5. **`Service.Run`**: `repo.Validate` → `repo.Log` (the range start is a hash or a branch/tag name; commits come back oldest first; it runs three independent git reads **concurrently** — the range log, one `git log --grep` over the release ref collecting the commits it says it cherry-picked, and one `git log --patch | git patch-id` over the range — then applies both results to flag already-released commits and commits that land the same change twice) → (if `jira.filter.jql` is set and a searcher exists) `searcher.SearchByJQL` for the filter keys → `builder.Build` (calls `issue.Provider.LoadByKeys` only when commits or the filter name tickets) → `renderer.Render` → `writer.Write`.
6. **`cli.generate`** presents the result (commit count + output path) and returns the process exit code.

**Cancellation:** `SIGINT`/`SIGTERM` cancels the context, which propagates into git and Jira calls.

## 7. Deployment view

- **Build:** `go build -o shipnotes .` → one static binary, no install step.
- **Run anywhere** Go-built binaries run, provided `git` is on `PATH` (and, with `jira.enabled`, the Jira host is reachable).
- **Configuration at runtime:** `.shipnotes.yml` in the repo root (created by `shipnotes init`), an optional uncommitted `.shipnotes.local.yml` merged over it, then per-key overrides; precedence is main file < local file < env var (`SHIPNOTES_<KEY>`, a real env var winning over the files in `env_files`, where the first file listed wins) < flag (`--<dotted.key>=`). Jira is opt-in (`jira.enabled`). The GitHub repository (`github.repo`) is inferred from the git remote when unset and is optional — the notes still render (with commit/PR links omitted) when none can be determined.
- **Release & distribution:** `const version` in `main.go` is the one source of the version. A push to `main` that changes it to a version with no tag yet makes `.github/workflows/release.yml` run the tests, tag `v<version>`, and run **GoReleaser** (`.goreleaser.yaml`) to cross-compile the binary for linux/darwin/windows × amd64/arm64, package one `.zip` per platform (`darwin` named `macos`) plus a `checksums.txt`, and publish a GitHub release. `shipnotes --version` reports that const. Nobody tags by hand. GoReleaser is dev/CI-only tooling — it never ships in the binary, so goal 2 (one runtime dependency) still holds.

## 8. Crosscutting concepts

- **Configuration & inference** — precedence is flag (`--<dotted.key>=`) > real env (`SHIPNOTES_<KEY>`) > `.env` > `.shipnotes.local.yml` > `.shipnotes.yml`, and every layer passes through the same validation (the three gates, §5). The optional `github.repo` additionally falls back to the inferred git remote, `git.shipped_ref` to the remote's default branch (`origin/HEAD`), and the range start to `git.last_ref`, then the newest reachable tag on `git.remote`. A wrong inference is silent (a valid but wrong branch just finds nothing), so the inferred range-start tag and shipped ref are printed with a note that they were inferred (an inferred GitHub repository is not printed; only a missing or non-`github.com` one warns). See §7 and `infrastructure/config`, `infrastructure/git/remote.go`.
- **Error handling** — return errors with descriptive, user-facing prose; handle with the early-return guard pattern; no panics (except `template.Must`).
- **Progress reporting** — the `report.Reporter` port keeps the domain free of the terminal; `infrastructure/terminal` provides colored output via a small ANSI helper.
- **Concurrency** — the program is sequential except in `infrastructure/git`, where `Log` issues its three independent reads of the repository at once (`sync.WaitGroup.Go`). Each goroutine writes to one variable of its own and none touches the `report.Reporter`, so progress output stays single-threaded and there is no shared mutable state to guard. The functions that interpret those reads (`markAlreadyShipped`, `markDuplicates`) are pure and run after the wait.
- **Output stability** — the JSON output (its schema), the built-in Markdown template (`markdown/templates/shipnotes.tmpl`) and the config templates' `markdown.template`, plus golden tests, are the output contract (see §11 / the testing strategy). Templates name every variable in full and read only the JSON data (CLAUDE.md, "Writing templates").
- **Workflow-agnosticism** — no hard-coded commit types, groups or "done" statuses in Go code. The config's groups and ordered commit parsers decide everything; the templates `shipnotes init` writes are examples, not built-in defaults. A commit no parser groups is still shown, under "Ungrouped" (KTD16). Already-shipped detection is evidence, not opinion: `git.shipped_ref` says *where* to look, git's own records (the `cherry-pick -x` trailer, or the patch id of the change) say *what* shipped, and the result is only a per-commit flag that a parser's `already_shipped` condition may route. It finds nothing, and changes nothing, on a team that never lands the same change twice.

## 9. Architecture decisions

| Decision | Rationale |
|----------|-----------|
| **Hexagonal / DDD layering** | Keeps a pure, testable domain and isolates git/Jira/FS/terminal behind ports. |
| **Standard library first; `gopkg.in/yaml.v3` the one dependency** | Simplicity, security, and a trivial build/run story. The config is a hand-edited file, so YAML's comments and editor schema support outweigh the zero-dependency rule; a JSON config or a hand-written YAML subset were rejected. The config is decoded to `yaml.Node` first because nodes keep the line numbers that config errors report. |
| **A hand-written config JSON Schema, kept in step by a key-set test** | Editors (via `yaml-language-server`) autocomplete and flag the config only with a schema, but the Go validation stays the one judge of what is valid. Generating the schema from the structs was rejected: it would need a dependency or a reflection-based generator, and it could not express the `/pattern/flags` regex shape or the `skip`/`break`/`add_group` action forms that custom unmarshalers read. Go has no standard-library JSON Schema validator, so only the set of keys is tested; value rules (types, regex shape) are kept in step by review. It is published by path in the repository, so the URL for a release tag needs no release asset. |
| **Shell out to `git` rather than a Go git library** | Avoids a heavy dependency; matches the "use what's installed" philosophy. |
| **Golden-file tests for output** | Treats rendered Markdown as a contract; any change is a reviewed diff. |
| **Infer the GitHub repository from the git remote** | Keeps `github.repo` out of the config in the common case: the links work with no GitHub setting at all. |
| **One optional `github.repo` key (KTD11)** | The renderer only ever needed the GitHub *base URL*, so one key holds it; v1's `SHIPNOTES_GITHUB_REPO` env var maps to it unchanged, and the v1 `--github-repo` flag became `--github.repo=`. It accepts a URL, an SSH remote, or the bare `org/repo` (assumed `github.com`), parsed by `git.ParseGithubSpec`. It is **optional**: when neither the config, an override, nor the git remote yields one, the cli warns and writes the notes with every commit and pull-request `url` empty, which a template tests with `{{ if $commit.url }}`; a non-`github.com` host warns too (the links use GitHub's `/commit/` and `/pull/` scheme). An explicit but unparseable value is fatal, since the user named a specific repo. |
| **Every config key settable as a dotted-path flag, pre-scanned before stdlib `flag` (KTD9)** | Lets a run override any key with no file edit (CI, one-off JQL) — `--<dotted.path>=`, with `+=`/`^=` for lists. The cli takes these arguments out before `flag` parses the fixed per-run flags, so `flag` keeps its help and error handling, and an unknown dotted path is reported by gate 3 with the key named. The v1 flags (`--jql`, `--jira-*`, `--github-repo`, …) are removed and fail as unknown flags. Config resolution (`github.repo` parsing, shipped-ref and range-start inference) lives in the cli composition root, which keeps `config` and `git` as independent sibling adapters. |
| **No config file is an error pointing at `shipnotes init`, not a built-in default** | Setup is explicit: a repository without `.shipnotes.yml` exits non-zero with the hint. `init <template>` writes an embedded template (`conventional`, `jira_simple`, `jira_conventional` or the fully documented `example`; `$schema` pinned to the release tag) to the repo root with `O_EXCL`, so it never overwrites either spelling of the config. It never edits `.gitignore`; it prints a hint to ignore `.shipnotes.local.yml`. This ends v1's zero-config promise. |
| **Groups come from ordered, config-driven commit parsers, in a domain package `parser` (KTD2)** | v1 grouped by Jira status with two regexp flags as its only opinions; teams wanted their own sections (conventional-commit types, "has deployment steps", "not done"). A parser is a set of regex conditions that must all match, plus `add_group` / `skip` / `break` actions, run in config order. The engine imports only the standard library, so it sits in the domain; the config adapter turns YAML into its `Rule` values and it never reaches into git or Jira. |
| **Regex literals are `/pattern/flags` (KTD13)** | One notation for every regex in the config, with the flags `i`, `m`, `s` mapped to RE2's `(?ims)`. Go's RE2 has no lookahead, so `(?!…)` is rejected at validation with a message naming the lookaround; every condition has a negated `*_not` form to cover what a negative lookahead would do. |
| **Overrides apply to the merged YAML tree, then three validation gates run one rule set (KTD3, KTD4)** | Applying env and flag overrides to the `yaml.Node` tree before decoding keeps one decode path and one validator for every layer. Gate 1 checks the committed file alone, so a bad shared config fails for everyone with its own line number; gate 2 adds the local file; gate 3 adds the overrides and the run-time requirements. Every problem names its gate, key path and source, so the user knows which layer to fix. |
| **`.env` keeps working, as an env override layer (KTD10)** | `LoadDotEnv` writes into the process environment, so v1 `.env` files keep working and a real env var still wins over the file. |
| **Jira is opt-in; credentials come from env files, not commands (KTD7, KTD8)** | Many repos want grouped notes without Jira; with `jira.enabled: false` the client is never built and no request is made. Secrets stay out of git through `env_files` (`.env.local`, `~/.env.local`, ...) or `.shipnotes.local.yml`. Credential commands (`*_command` run with `sh -c`) were dropped before 1.0.0: a committed config could run any command on the machine of whoever runs shipnotes, and fetching secrets is not shipnotes' job. A plain `jira.token` in the committed `.shipnotes.yml` warns. |
| **Ticket keys are extracted in the domain builder with configured regexes (KTD6)** | v1 hard-coded one `PROJ-123` pattern in the git adapter. `jira.commit_subject_regex` (default `/^[a-z]+-[0-9]+/i`) and the optional `jira.commit_body_regex` move the decision to config; the body regex is off by default because squashed-PR bodies name many tickets. The revert flags left `commit.Commit` (parsers classify reverts); `IsAlreadyShipped` stayed, because deciding it needs git history outside the commit. |
| **The 1.0.0 release is a breaking major (KTD15)** | The config file replaces every v1 flag and the output layout changed, so no v1 invocation keeps working. |
| **`jira.filter.jql` as the sole release-ticket source (no `--ids`, no interactive prompt)** | One non-interactive, script-friendly input; JQL expresses both explicit key lists (`key IN (…)`) and richer selections (`fixVersion`, `project`). The Jira search reuses the existing `/search/jql` adapter. An empty value falls back to keeping every ticket in the commit range. |
| **Warn (don't fail) when `jira.filter.jql` matches no issues** | A zero-result query is valid but rarely intended, so the Jira adapter emits a warning and the run continues. The builder distinguishes "no filter" (nil keys) from "filter matched nothing" (non-nil empty list: every ticket is outside the release). |
| **The v2 model replaces v1's; Markdown is a user template over the JSON output** | `notes.ReleaseNotes` is the JSON-shaped model; the v1 summary types (`SummaryData`, `StatusGroup`, `IssueView`) and the `StatusMatcher`/`CommitMatcher` gates are gone. JSON is one `notes.Renderer`, `encoding/json` with two-space indent and HTML escaping off. The Markdown renderer wraps it: it decodes the JSON text (`UseNumber`) into maps and lists and executes `markdown.template`, or the built-in template, on that, with `missingkey=error` and one extra function, `join`. Going through the JSON bytes guarantees the template sees `--format=json` exactly, `$schema` included; handing the template the Go structs would expose Go field names and a second contract. The earlier `view.go`, which flattened the model into pre-formatted rows with links and pipe escaping, was removed: links, per-group ticket indexes and ungrouped commits are in the model instead, so a template can lay out any grouping without computing it. `markdown.ParseTemplate` is shared with config validation (gate check of `markdown.template`, reporting the template's own line in the file), the one adapter-to-adapter import (`config` → `markdown`, acyclic). A YAML block scalar was chosen over a second YAML document for the template: in a raw document, Markdown `#` headings would be comments and a line starting with `{{` would parse as a flow mapping, and the local merge, gates, overrides and editor schema all work on one document. |
| **Read the cherry-pick link from the release branch, not from the commits in the range** | An issue already released out-of-band should not read as new work. The direction is the whole decision: git writes the `cherry picked from commit …` trailer on the **copy**, naming the original. In the workflow this serves — a fix lands on a development branch, is cherry-picked onto a release branch, and ships from there — the commit that later arrives in the reported range *is* the original and carries no trailer. Inspecting that commit can therefore never detect it; the only record lives in what the release branch says it took. So the lookup runs backwards: one `git log --grep` over `git.shipped_ref` collects every commit it claims to have copied, and anything in the range named there has shipped. That ref is required evidence, hence `git.shipped_ref`, defaulting to the repository's default branch. The whole ref is scanned rather than a slice of it because a copy can predate the range it was taken from, so any cutoff risks missing one. Costs: a pick made without `-x` is invisible, and a rewritten original breaks the link. The result is only a per-commit flag (`commit.Commit.IsAlreadyShipped`). A parser's `already_shipped: true` condition routes such commits (to a group, or `skip`), and `already_shipped: false` matches only new work, so the config decides what the notes do with them. |
| **Pair up duplicate commits *inside* the range, by trailer and by patch id** | The release-branch scan above covers only one shape of the workflow. The other has both copies in one range: a fix is applied to the release branch directly, ahead of the release, and the development branch is merged in afterwards — so the range holds the copy that shipped early *and* the original that came over with the merge. The backwards scan flags only the original, so the early copy would read as new work. So `markDuplicates` also pairs commits within the range, on two kinds of evidence, because they fail in different places: an `-x` trailer naming another in-range commit is an explicit link that survives a pick adapted around a conflict, and an identical `git patch-id` is content equality — the only signal left when the pick was made without `-x` (a web UI, say). Both members of a pair are flagged, not one: flagging a single side would leave that change looking like new work, while a genuinely new commit on the same ticket stays unflagged. Costs: one `git log --patch \| git patch-id --stable` over the range, streamed rather than buffered because a release diff can be large; it fails open like the release-ref scan. A merge commit has no patch of its own, so it can never pair with anything. A reverted-then-reapplied change also shares a patch id with its original without being a copy, so a patch-id group with a member named by an in-range `This reverts commit …` line is skipped. Deliberately out of scope: a copy sitting *behind* the range start with no `-x` trailer — finding it would mean computing patch ids over the release ref's whole history, and `git cherry` cannot substitute because the range-start ref is an ancestor of `HEAD`, so its symmetric difference is empty. |
| **Status-specific Jira API error messages with Jira's own detail** | `infrastructure/jira` parses the error body (`errorMessages`) and tailors the "Possible causes / Troubleshooting" guidance per HTTP status (400 → JQL, 401 → credentials, 403 → permissions, 404 → endpoint, 429 → rate limit), so a malformed JQL points at the query instead of generic credential advice. |
| **Release via GoReleaser + GitHub Actions, driven by `const version` in `main.go`** | Reproducible cross-platform binaries with checksums, with no hand-built release steps; the tooling is CI-only and adds no runtime dependency. The version lives in the code rather than in a hand-pushed tag, so the commit that bumps it *is* the release: a push to `main` carrying a version with no tag yet makes the workflow tag `v<version>` and publish, and a version that is already tagged makes it exit. |
| **Single `#` (h1) per document, no `---` rules** | `# Release notes` is the built-in template's lone document title; each group, "Ungrouped" and "Missing tickets" render as `##` sections rather than competing h1s. One h1 is the canonical Markdown title convention — it keeps the heading outline well-formed for tables of contents, anchor generation, and Markdown linters, and reflects that the whole file *is* one release-notes document with several sections. The horizontal rules that previously separated those h1 blocks were dropped: an `##` heading already reads as a section break in every Markdown viewer, so the rules added visual noise without semantic value. |

## 10. Quality requirements

- **Correctness gate:** `go build`, `go vet`, `go test ./...`, and `golangci-lint run ./...` must all pass with zero issues before any task is considered complete.
- **Readability:** code understandable by people who have never written Go (§1).
- **Output stability:** golden tests must pass; intentional changes regenerate goldens (`go test ./internal/infrastructure/markdown ./internal/infrastructure/jsonoutput ./internal/cli -update`) and review the diff. Each `testdata/cases/*.json` fixture (a model, links included) has a Markdown `*.golden` (built-in template) and a JSON `*.json.golden`; each config template's Markdown has a `template_<name>.golden` for the `tickets_across_groups` case.

## 11. Risks and technical debt

- **Dependence on the external `git` CLI** — behavior/format differences across git versions are a latent risk; mitigated by parsing a stable `git log` format.
- **Jira REST API coupling** — API/auth changes can break issue loading; isolated to `infrastructure/jira`.
- **Golden tests are strict** — any unintended whitespace/template change fails the build (this is by design, but means template edits need care).
- **The JSON Schema is kept in step by hand** — `schema_sync_test.go` checks only key sets. A change to a value rule (regex shape, action forms, required keys) needs a matching schema edit, or editors flag valid configs or miss invalid ones.
- **No `GIT_TERMINAL_PROMPT=0` on `git ls-remote`** — finding the default range start against an authenticated network remote can prompt for credentials. Pass `<ref>` or set `git.last_ref` to avoid the lookup.

## 12. Keeping this document in sync

This file is **not** auto-generated; it is maintained by whoever (human or AI) changes the code. The contract: **when a change crosses one of the boundaries below, update the named section in the same commit/PR.**

| If you change… | Update section(s) |
|----------------|-------------------|
| A package: add / remove / rename, or move responsibility between packages | §5 Building block view (and the directory map in `CLAUDE.md`) |
| A **port** (interface in `domain/*` or `application/app.go`) or its adapter | §5 (Level 2 port/adapter tables) |
| The end-to-end flow / order of steps in `application/app.go` or `cli/cli.go` | §6 Runtime view |
| Runtime requirements, build command, or configuration (env vars, `.env`, inference) | §2 Constraints, §7 Deployment, §8 Crosscutting |
| Add or remove a dependency (`go.mod`) | §1 (goal 2), §2 Constraints, §9 Decisions |
| A significant design decision or trade-off | §9 Architecture decisions |
| The output contract (template / golden files) | §1 (goal 3), §10, §11 |

If a change makes a statement here false, fix the statement — a drifted architecture doc is worse than none. Keep edits surgical: change the affected rows/sections, not the whole document.
