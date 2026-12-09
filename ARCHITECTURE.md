# Architecture — shipnotes

Format: **arc42 (light)** — a trimmed subset of the [arc42](https://arc42.org) template that keeps the sections worth maintaining for a small, single-binary tool and drops the ceremony.

> [!IMPORTANT]
> **This document is a living contract and must stay in sync with the code.** Any change that alters the structure described here — adding/removing/renaming a package, changing a port (interface) or adapter, changing the end-to-end flow, adding a dependency, or changing the runtime/deployment story — **must update this file in the same change**. See [§12 Keeping this document in sync](#12-keeping-this-document-in-sync) for the exact map of code → section. Cosmetic edits (renaming a local variable, fixing a typo, internal refactors that don't cross a package or port boundary) do not require an update.

---

## 1. Introduction and goals

`shipnotes` generates release notes from git history as Markdown or JSON. Routing rules configured in `.shipnotes.yml` sort each commit into groups; when Jira is enabled, each commit is also linked to its Jira tickets and their status.

**Top quality goals (in priority order):**

| # | Goal | What it means in practice |
|---|------|---------------------------|
| 1 | **Readability for non-Go readers** | A few obvious lines beat one clever line. Every exported symbol has a plain-English doc comment. |
| 2 | **One runtime dependency** | One static binary; needs only the `git` command, plus network access to the Jira REST API when `jira.enabled` is on. The one external Go module is `gopkg.in/yaml.v3`, which reads the config file (see §9). |
| 3 | **Stable output contract** | The exact Markdown produced is locked by golden-file tests; rendering changes are deliberate, reviewed diffs. |
| 4 | **Workflow-agnostic** | The tool has no built-in notion of commit types, groups or "done" statuses. Every opinion lives in the config: the groups and their order, and the ordered routing rules whose condition trees (`subject`, `body`, `already_shipped`, the Jira-only `ticket_*` conditions, combined with `and`, `or` and `not`) add a commit to groups, `skip` it or `break`. Jira is opt-in (`jira.enabled`), and `jira.filter.jql` optionally names the release's tickets: each ticket's `match_filter` says whether the query returned it, and a `ticket_filter_match: false` routing rule routes commits carrying one it did not. Already-shipped detection reads git's own records (`cherry-pick -x` trailers on `git.shipped_ref`, and duplicate changes inside the range), so it states a fact about the repository, not a workflow preference; it only sets a per-commit flag that routing rules may route. `shipnotes init <template>` writes one of the config templates (`templates/`). |

**Primary use case:** a developer runs `shipnotes` (or `shipnotes <ref>`) in a repository with a `.shipnotes.yml` and gets a `SHIPNOTES.md` laid out by the config's `markdown.template` (or, with `--format=json`, a `SHIPNOTES.json`) covering everything from the last release tag (or `<ref>`) to `HEAD`.

## 2. Constraints

- **Language/toolchain:** Go (see `go.mod` for the version). `gofmt`/`gofumpt`, `go vet`, and `golangci-lint` (all linters on, a documented few off) are the arbiters of style; they must report zero issues.
- **Standard library at runtime, plus `gopkg.in/yaml.v3`.** Each other capability maps to a Go built-in: templating → `text/template`, HTTP → `net/http`, URL/email validation → `net/url`/`net/mail`, CLI flags → `flag`. `.env` parsing and ANSI color are tiny hand-written helpers. YAML config parsing is the one capability the standard library lacks. Adding a dependency requires real justification.
- **No stateful globals.** Package-level `var`s only for compiled regexps and the parsed template (immutable, shared).
- **Errors, not panics** (the lone exception is `template.Must` at startup).

## 3. Context and scope

```mermaid
flowchart LR
    User(["User<br/>CLI args, config"]) --> Shipnotes["shipnotes<br/>single binary"]
    Shipnotes --> Output[/"SHIPNOTES.md<br/>or SHIPNOTES.json"/]
    Shipnotes -->|local subprocess| Git[("git command")]
    Shipnotes -.->|"HTTPS, read-only,<br/>when jira.enabled"| Jira[("Jira REST API")]
```

**External interfaces:**

| Partner | Direction | Via |
|---------|-----------|-----|
| The user | in: an optional `<ref>` + flags; out: a Markdown or JSON file + console progress | `flag` (after the config-override pre-scan), stdout |
| A git repository | in: refs, commit log | the `git` CLI as a subprocess |
| Jira (opt-in) | in: issue fields (summary, status, created, project) and JQL search results | Jira REST API, read-only, over HTTPS |
| Configuration | in: groups, routing rules, preprocessors, Jira and git settings, an optional GitHub repo (inferable from the git remote) | `.shipnotes.yml` < `.shipnotes.local.yml` < env (`SHIPNOTES_*`, real env over the nearest `.env`) < `--<dotted.key>=` flags |

## 4. Solution strategy

- **DDD / hexagonal (ports-and-adapters).** A pure domain core surrounded by adapters. Dependencies point only inward: `cli → application → domain ← infrastructure`.
- **Ports are Go interfaces owned by inner layers; adapters are structs in `infrastructure`/`cli` that satisfy them.** This keeps the domain testable with fakes and free of I/O.
- **One composition root** (`internal/cli/app.module.go`, `newAppModule`) is the single place that wires concrete adapters into the application service.
- **Golden-file tests** lock the rendered Markdown so output changes are deliberate.

## 5. Building block view

### Level 1 — layers

```mermaid
flowchart LR
    CLI["cli<br/>driving adapter +<br/>composition root"] --> App["application"]
    App --> Domain["domain<br/>entities + ports, no I/O"]
    Infra["infrastructure<br/>adapters that implement the ports"] --> Domain
```

| Layer | Package(s) | Responsibility | May import |
|-------|-----------|----------------|------------|
| **domain** | `internal/domain/{commit,issue,notes,routing,routing/conditions,report}` | Entities, domain rules, and the **ports** (interfaces) the core needs. | stdlib + other domain packages only |
| **application** | `internal/application` | Orchestrates the use case through ports. Owns the `Writer` and `IssueSearcher` ports. | domain |
| **infrastructure** | `internal/infrastructure/{git,jira,markdown,jsonoutput,config,terminal,fileoutput}` | Adapters implementing the ports (git, Jira, Markdown, JSON, config, terminal, file output). | domain |
| **cli** | `internal/cli` | Interface layer (`cli.controller.go`: parse args, run, present) + composition root (`app.module.go`: build adapters). The only package that imports every layer. | all |

### Level 2 — ports and their adapters

| Port (interface) | Declared in | Adapter (implementation) |
|------------------|-------------|--------------------------|
| `commit.Repository` (`Validate`, `Log`) | `domain/commit/repository.port.go` | `infrastructure/git` (`repository.adapter.go`, `parser.go`) |
| `issue.Provider` (`LoadByKeys`) | `domain/issue/provider.port.go` | `infrastructure/jira` (`client.adapter.go`, `issue.mapper.go`, `api_*.dto.go`, `*.errors.go`) |
| `application.IssueSearcher` (`SearchByJQL`) | `application/issue_searcher.port.go` | `infrastructure/jira` (`client.adapter.go`) |
| `notes.Renderer` (`Render`) | `domain/notes/renderer.port.go` | `infrastructure/jsonoutput` (`renderer.adapter.go`; writes `$schema` first); `infrastructure/markdown` (`renderer.adapter.go` + `parse.go` + `templates/shipnotes.tmpl`, the default output), which wraps the JSON renderer and runs the template on its decoded output |
| `notes.GithubIndex` (`PullRequests`, `Commits`) | `domain/notes/github_index.port.go` | `infrastructure/git` (`github_index.adapter.go`; `git ls-remote` for `refs/pull/*/head`, and `rev-parse` + `for-each-ref --contains` over the GitHub remote's fetched branches) |
| `report.Reporter` | `domain/report/reporter.port.go` | `infrastructure/terminal` (`console.adapter.go`) |
| `application.Writer` (`Write`) | `application/writer.port.go` | `infrastructure/fileoutput` (`writer.adapter.go`) |

### Level 2 — domain internals

- **`notes.Builder`** (`domain/notes/builder.service.go`; its settings in `settings.dto.go`, helpers in `ordering.go` and `release_notes_assembly.go`) — the domain service that turns the range's commits into the `notes.ReleaseNotes` model, following `notes.Settings` (ticket-key regexes, compiled routing rules, configured group and project order). It extracts ticket keys per commit with the configured subject regex (and body regex when set; a capture group, when present, is the key; keys are upper-cased). With no subject regex (Jira off) no commit has tickets and Jira is never called. It loads the range's tickets plus the filter's through `issue.Provider`, runs `routing.Classify` per commit on a `routing.Commit` holding one `routing.Ticket` per key (status, title, the project key and title the notes show, and whether the filter returned it; with no filter every ticket counts as returned), keeps every ticket key on the commit (an outside ticket is in the model with `match_filter: false`), drops skipped commits from every structure, then orders groups and projects (config order, then the rest alphabetically; empty ones left out) and tickets (creation date, unknown dates last, then key by number). Missing tickets are filter tickets no range commit carries, computed before any skip; they join `tickets` (with `missing_in_range: true` and no commits) before tickets and projects are ordered, so they share the ticket order and their project is in `projects`, and `missing_tickets` lists their keys. With a GitHub index (the cli passes one only when `github_markdown_links` is on), it then collects every `(#N)` and hash-like word (7–40 hex characters) from the kept commits, asks `notes.GithubIndex` once per kind which exist, and rewrites each kept commit's `topic` and `body` so the confirmed ones become Markdown links (`links.go`'s `linker`, built whole in one builder method, which also adds the Jira half when `ReplaceTicketLinks` is on); existing links and URLs are left alone, and the routing rules have already matched the original text. Depends on `issue.Provider`, `notes.GithubIndex` and `report.Reporter`.
- **`notes` model** (`domain/notes/*.dto.go`, rooted at `release_notes.dto.go`) — `ReleaseNotes` with `generated_at`, `repository_url`, `commits`/`commits_order`, `groups`/`groups_order` (each group an object with its `commits` and its own `tickets` index and `tickets_order`), `ungrouped`, `projects`/`projects_order`, `tickets`/`tickets_order` (every ticket with `match_filter` and `missing_in_range`) and `missing_tickets` (keys into `tickets`), cross-referenced by key; commits and tickets carry a complete `url`, and commits their `pull_requests`. Its JSON tags are the `schema/shipnotes-output.schema.json` shape and every list/map is non-nil so JSON shows `[]`/`{}`. It is index-rich on purpose: a Markdown template sees only this data. `Coordinates` (repo/Jira base URLs as a domain value object) reach the builder through `notes.Settings`, and `links.go` builds every URL from them.
- **`routing` engine** (`domain/routing/`: `regex.go`, `condition.port.go`, `{all,any,not}.condition.go`, `rule.entity.go`, `classify.service.go`) — the routing engine, which `notes.Builder` runs per commit. `ParseRegex` compiles the config's `/pattern/flags` notation (flags `i`, `m`, `s`) into a Go regexp and rejects anything else, including patterns RE2 cannot compile. A `Rule` is one `Condition` (an interface with `Holds(Commit) bool`; nil matches every commit) plus actions. `All`, `Any` (stops at the first true) and `Not` combine conditions. `Classify` runs the ordered rules over one commit: each rule whose condition holds runs its actions, which add groups (no duplicates), `Break` stops later rules, and `Skip` drops the commit at once.
- **`routing/conditions`** (`domain/routing/conditions/`) — every leaf condition, one `<key>.condition.go` file each, each a `Definition` (`definition.dto.go`) (config key, value kind regex or bool, `NeedsJira`, description, constructor), listed in `registry.go`. A ticket condition holds when any of the commit's tickets matches, and an empty ticket field never matches. The config's rule walk (`config/rule_walk.go`) reads keys, value kinds and the Jira need from the registry and builds each condition with its constructor; the cli receives built conditions.
- **`commit` / `issue` entities** — `Commit` (no ticket or revert classification of its own — the builder and routing rules decide those — with `ExtractCherryPickSources` for git's `cherry-pick -x` trailer, and an `IsAlreadyShipped` flag the git adapter fills because deciding it needs to look outside the single commit) and `Issue` (the loaded issue's key, title, status, project key and name, and creation date; the Jira adapter requests `summary,status,created,project`).

### Supporting infrastructure (non-port helpers)

- `infrastructure/git/remote.go` — `InferDefaultBranchRef` reads `refs/remotes/origin/HEAD` for the default `git.shipped_ref`; `NewestReachableTag` finds the default range start (the newest tag on the configured remote, `git ls-remote --tags --sort=-v:refname`, whose commit is an ancestor of `HEAD`, or `ErrNoRangeStart`); `InferRemoteBaseURL` derives the GitHub base URL from the git remote (`origin`, then `upstream`), resolving SSH host aliases via `ssh -G`; `ParseGithubSpec` turns an explicit `github.repo` value (a URL, an SSH remote, or the bare `org/repo` shorthand → `github.com`) into the same base URL; `MatchingRemote` names the remote (`origin`, then `upstream`) whose URL points at that base URL, which the GitHub index reads.
- `infrastructure/config/{env_files.go,dotenv.go}` — `LoadDotEnv` reads the `.env` into the process environment (a real env var wins), so its values reach the config as env overrides (KTD10). Hand-written `.env` reader.
- `infrastructure/config/{*.dto.go,*.enum.go,file.go,merge.go}` — the config file. `LoadFiles` finds `.shipnotes.yml|yaml` and the optional `.shipnotes.local.yml|yaml` (both spellings of one file is an error; no main file is `ErrNotFound`), checks each file's keys and value types on its own so a problem names its file and line, merges the local file over the main one (maps key by key, arrays and scalars replaced whole), and decodes the result into `Config`. It runs validation gates 1 (main file alone) and 2 (main + local) and keeps the `yaml.Node` trees for gate 3.
- `infrastructure/config/{paths.go,override.go}` — env and flag overrides. `configKeys` reflects over `Config`'s yaml tags to list every overridable dotted path (a list is one key) and how its text is read: strings as-is, other scalars by YAML, lists as a JSON array. `EnvOverrides` reads `SHIPNOTES_<UPPER_SNAKE_PATH>` (plus `__PREPEND` / `__APPEND`) for known keys only, ignoring other `SHIPNOTES_*` vars; `FlagOverride` recognizes `--<dotted.path>[+|^]=<value>`. `applyOverrides` lays them over the merged tree in order (env, then flags: R7) without modifying it, `+=` / `^=` extending a list, checks each override's keys and types on its own, and reports each override it cannot apply with its source (`env NAME` or `flag --path=`, never the value).
- `infrastructure/config/secret.go` — `CommittedTokenWarning` flags a plain `jira.token` in the committed `.shipnotes.yml`. `jira.email` / `jira.token` are plain values, required at gate 3 when `jira.enabled` is true; they usually come from an env file.
- `infrastructure/config/env_files.go` + `dotenv.go` — `LoadEnvFiles` reads `env_files` (with overrides applied, default `[.env]`) and loads each file into the process environment: relative paths start at the main config file's folder, `~/` is home, a missing file is skipped, an unreadable one is an error. The first value set wins, and a real environment variable is never overwritten.
- `infrastructure/config/envref.go` — at gate 3, `Finalize` replaces every string value that is wholly `$NAME` or `${NAME}` with that environment variable (so a token can keep the name the project's `.env` already uses); an unset variable is a problem naming the key and its file line. Only whole values expand, so regexes and JQL with a `$` are untouched.
- `infrastructure/config/{finalize.go,checker.service.go,rule_walk.go}` — the three validation gates (KTD4). One rule set (`validateTree`: the routing rule walk, the Jira regexes compile via `routing.ParseRegex` and are non-empty, every preprocessor is known; removed keys such as `jira.filter.group` and `git.commit_parsers` are reported with a pointer to what replaced them) runs on the main file (gate 1), main + local (gate 2) and the final tree (gate 3). Only gate 3 checks values a run requires: Jira base URL, subject regex and credentials when `jira.enabled` (the credential commands run only once everything else is valid, since they can prompt), and no `ticket_*` condition (any registry entry with `NeedsJira`, at any depth) or `jira_markdown_links` preprocessor when it is off. A routing rule is read by one walk, `config/rule_walk.go`, which the gate checker runs on every rule at every gate: in one pass over the rule's YAML node it checks the shape (a map, no repeated key, a non-empty `and`/`or` list of non-empty maps and a non-empty `not` map, known keys, the value kind each registry entry names), compiles each regex once and rejects an empty one, checks that the rule has an action and every `add_group` a name, reports ticket conditions at gate 3 when Jira is off, and builds the `routing.Condition` that `Finalize` returns on `config.Rule.When`. Each problem names the full path, such as `routing[2].or[1].subjet`, at its key's line. `checkKeys` in `file.go` reports unknown keys elsewhere in the config, and `Rule.UnmarshalYAML` decodes only a rule's actions. Rule problems therefore arrive with the checker's batch, after a file's top-level key typos are fixed. `Finalize` applies the overrides and runs gate 3. Every `Problem` names its gate, key path and source: the file and line that holds the node (merged trees share nodes, so a node still names its file), else the last override that set the key or one above it. A missing value points at the key that made it required. Validation stops at the first gate with problems and reports all of them; `cli/print_config_error.go` prints them.

- `schema/shipnotes.schema.json` — the hand-written JSON Schema (draft 2020-12) of the config file, for editor autocomplete only: shipnotes never reads it at run time. `config/schema_sync_test.go` fails when its property paths and the Go config's keys differ in either direction (the `configKeys` registry, plus the fields of list items such as `groups[]`). A second test fails when the schema's `condition_keys` and the routing conditions registry disagree on a key or its value type. `templates/example.config_template.yml` is the commented reference of every key.
- `schema/shipnotes-output.schema.json` — the hand-written JSON Schema of the JSON output. Every output file names it in `$schema`, pinned to the writing version's tag (`cli.outputSchemaURL`). `jsonoutput/schema_sync_test.go` fails when its properties or `required` lists differ from the `notes` model's JSON keys.

## 6. Runtime view

The end-to-end flow (start reading at `internal/application/generate_notes.service.go`, `Run`):

```mermaid
flowchart LR
    A[args] --> B["load + validate config<br/>(3 gates)"] --> C[resolve range start] --> D[git log]
    D --> E["Jira, when enabled:<br/>JQL filter search, load tickets"] --> F[run routing rules] --> G[preprocessors]
    G --> H[build model] --> I[render Markdown or JSON] --> J[write file]
```

The same run by layer and component. Keep this diagram current (see `CLAUDE.md`, "Keep ARCHITECTURE.md in sync"): one participant per component, one arrow per action.

```mermaid
sequenceDiagram
    autonumber
    actor User
    box cli
        participant CLI as cli.Run<br/>(controller)
        participant Module as cli app module<br/>(composition root)
        participant Resolver as cli resolver
    end
    box application
        participant Service as application.Service
    end
    box domain
        participant Builder as notes.Builder
        participant Routing as routing.Classify
    end
    box infrastructure
        participant Config as config
        participant Git as git
        participant Jira as jira
        participant Renderer as markdown / jsonoutput
        participant Writer as fileoutput
    end

    User->>CLI: shipnotes [ref] [--key=value] [flags]
    CLI->>Config: LoadFiles (gates 1–2), LoadEnvFiles, Finalize (gate 3)
    Config-->>CLI: Config with built routing conditions
    CLI->>Module: newAppModule(config)
    Module->>Resolver: GitHub base URL, shipped ref, range start
    Resolver->>Git: infer remote, origin/HEAD, newest reachable tag
    Resolver-->>Module: values + notices
    Module-->>CLI: service (adapters wired, Jira and GitHub index only when enabled), range start
    CLI->>Service: Run
    Service->>Git: Validate, Log (range, shipped-ref trailers, patch ids)
    Git-->>Service: commits, already-shipped flags
    opt jira.filter.jql set
        Service->>Jira: SearchByJQL
        Jira-->>Service: filter ticket keys
    end
    Service->>Builder: Build(commits, filter keys)
    opt commits or filter name tickets
        Builder->>Jira: LoadByKeys
        Jira-->>Builder: issues
    end
    loop each commit
        Builder->>Routing: Classify(commit, rules)
        Routing-->>Builder: groups or skip
    end
    opt github_markdown_links on
        Builder->>Git: GithubIndex: PullRequests, Commits
        Git-->>Builder: which exist
    end
    Builder-->>Service: notes.ReleaseNotes
    Service->>Renderer: Render (JSON, or template over the JSON)
    Renderer-->>Service: text
    Service->>Writer: Write SHIPNOTES.md / .json
    Service-->>CLI: result
    CLI-->>User: commit count + output path
```

Step by step:

1. **`cli.Run`** parses args (`args.go`): a leading `init` selects the subcommand, every `--<dotted.path>[+|^]=<value>` argument is taken out as a config override (`config.FlagOverride`), and the rest go to stdlib `flag` (`-o`, `--format`, `--repo-dir`, `-v/--version`; a removed v1 flag such as `--jql` is `flag`'s unknown-flag error). `--version` short-circuits, the repo dir is resolved, and `init <template>` writes the named embedded template (`templates/<name>.config_template.yml`, read through the root `templates` package; its `$schema` URL is re-pinned from `master` to this version's tag) to the repo root, refusing to overwrite and printing a `.gitignore` hint without editing it. A run sets up a signal-cancellable `context.Context`.
2. **`loadConfig`** runs `config.LoadFiles` on the repo root (gates 1–2; no file is `ErrNotFound`, which `cli/print_config_error.go` turns into a hint to run `shipnotes init`), warns via `CommittedTokenWarning`, loads the env files (`config.LoadEnvFiles`, which reads `env_files` with the overrides applied), then `config.Finalize` with the env overrides followed by the flag overrides (gate 3, so a flag wins).
3. **`newAppModule`** (`cli/app.module.go`, the composition root) compiles the config into `notes.Settings` (`builderSettings`/`ruleFrom`, which takes each rule's condition as the config built it and maps only the action kinds; the ticket regexes and projects only when Jira is on), resolves the repository context through `cli/resolver.service.go` (a `resolver` whose three git lookups are injected functions, so its table test runs no git; it returns the values plus ordered notices, which `newAppModule` prints before checking the error): the GitHub base URL (`github.repo`, else the inferred git remote; unparseable is fatal, none warns — or is fatal, as is a host other than `github.com`, when the `github_markdown_links` preprocessor is on), the shipped ref (`git.shipped_ref`, else the inferred `origin/HEAD`, printed; none turns the gate off) and the range start (the positional `<ref>`, else `git.last_ref`, else the hash of `git.NewestReachableTag`). Its provide functions build one dependency each: `provideIssueClient` builds the Jira client only when `jira.enabled` (provider and searcher stay untyped nil otherwise, so no request is made), `provideGithubIndex` the git `GithubIndex` only when `github_markdown_links` is on, and `provideRenderer` picks `markdown.New(cfg.Markdown.Template, jsonRenderer)` (default) or the `jsonoutput.New(outputSchemaURL(version))` renderer itself by `--format`. It passes the coordinates and `time.Now()` to the builder, and wires everything into `application.Service`.
4. The JQL is passed to the use case as configured (`jira.filter.jql`); with Jira off there is no searcher, so the use case ignores it. The default output is `SHIPNOTES.md`, or `SHIPNOTES.json` with `--format=json`.
5. **`Service.Run`**: `repo.Validate` → `repo.Log` (the range start is a hash or a branch/tag name; commits come back oldest first; it runs three independent git reads **concurrently** — the range log, one `git log --grep` over the release ref collecting the commits it says it cherry-picked, and one `git log --patch | git patch-id` over the range — then applies both results to flag already-released commits and commits that land the same change twice) → (if `jira.filter.jql` is set and a searcher exists) `searcher.SearchByJQL` for the filter keys → `builder.Build` (calls `issue.Provider.LoadByKeys` only when commits or the filter name tickets, and `notes.GithubIndex` only when a replace setting is on and the kept commits name a candidate) → `renderer.Render` → `writer.Write`.
6. **`cli.generate`** presents the result (commit count + output path) and returns the process exit code.

**Cancellation:** `SIGINT`/`SIGTERM` cancels the context, which propagates into git and Jira calls.

## 7. Deployment view

- **Build:** `go build -o shipnotes .` → one static binary, no install step.
- **Run anywhere** Go-built binaries run, provided `git` is on `PATH` (and, with `jira.enabled`, the Jira host is reachable).
- **Configuration at runtime:** `.shipnotes.yml` in the repo root (created by `shipnotes init`), an optional uncommitted `.shipnotes.local.yml` merged over it, then per-key overrides; precedence is main file < local file < env var (`SHIPNOTES_<KEY>`, a real env var winning over the files in `env_files`, where the first file listed wins) < flag (`--<dotted.key>=`). Jira is opt-in (`jira.enabled`). The GitHub repository (`github.repo`) is inferred from the git remote when unset and is optional — the notes still render (with commit/PR links omitted) when none can be determined.
- **Release & distribution:** `const version` in `main.go` is the one source of the version. A push to `master` that changes it to a version with no tag yet makes `.github/workflows/release.yml` run the tests, tag `v<version>`, and run **GoReleaser** (`.goreleaser.yaml`) to cross-compile the binary for linux/darwin/windows × amd64/arm64, package one `.zip` per platform (`darwin` named `macos`) plus a `checksums.txt`, and publish a GitHub release. `shipnotes --version` reports that const. Nobody tags by hand. Every push to `develop` or `master` and every pull request runs `.github/workflows/ci.yml`: `golangci-lint` and `go test ./...` as two parallel jobs, the tests' coverage uploaded to Codecov (`CODECOV_TOKEN` secret). GoReleaser is dev/CI-only tooling — it never ships in the binary, so goal 2 (one runtime dependency) still holds.

## 8. Crosscutting concepts

- **Configuration & inference** — precedence is flag (`--<dotted.key>=`) > real env (`SHIPNOTES_<KEY>`) > `.env` > `.shipnotes.local.yml` > `.shipnotes.yml`, and every layer passes through the same validation (the three gates, §5). The optional `github.repo` additionally falls back to the inferred git remote, `git.shipped_ref` to the remote's default branch (`origin/HEAD`), and the range start to `git.last_ref`, then the newest reachable tag on `git.remote`. A wrong inference is silent (a valid but wrong branch just finds nothing), so the inferred range-start tag and shipped ref are printed with a note that they were inferred (an inferred GitHub repository is not printed; only a missing or non-`github.com` one warns). See §7 and `infrastructure/config`, `infrastructure/git/remote.go`.
- **Error handling** — return errors with descriptive, user-facing prose; handle with the early-return guard pattern; no panics (except `template.Must`).
- **Progress reporting** — the `report.Reporter` port keeps the domain free of the terminal; `infrastructure/terminal` provides colored output via a small ANSI helper.
- **Concurrency** — the program is sequential except in `infrastructure/git`, where `Log` issues its three independent reads of the repository at once (`sync.WaitGroup.Go`). Each goroutine writes to one variable of its own and none touches the `report.Reporter`, so progress output stays single-threaded and there is no shared mutable state to guard. The functions that interpret those reads (`markAlreadyShipped`, `markDuplicates`) are pure and run after the wait.
- **Output stability** — the JSON output (its schema), the built-in Markdown template (`markdown/templates/shipnotes.tmpl`) and the config templates' `markdown.template`, plus golden tests, are the output contract (see §11 / the testing strategy). Templates name every variable in full and read only the JSON data (CLAUDE.md, "Writing templates").
- **Workflow-agnosticism** — no hard-coded commit types, groups or "done" statuses in Go code. The config's groups and ordered routing rules decide everything; the templates `shipnotes init` writes are examples, not built-in defaults. A commit no routing rule groups is still shown, under "Ungrouped" (KTD16). Already-shipped detection is evidence, not opinion: `git.shipped_ref` says *where* to look, git's own records (the `cherry-pick -x` trailer, or the patch id of the change) say *what* shipped, and the result is only a per-commit flag that a routing rule's `already_shipped` condition may route. It finds nothing, and changes nothing, on a team that never lands the same change twice.

## 9. Architecture decisions

| Decision | Rationale |
|----------|-----------|
| **Hexagonal / DDD layering** | Keeps a pure, testable domain and isolates git/Jira/FS/terminal behind ports. |
| **Files named `<subject>.<role>.go`, one named type per file, feature packages kept** | Readers coming from C#/.NET or NestJS should tell from a file name alone whether it holds an entity, DTO, enum, port, service, condition, adapter, error, mapper, controller or module (the vocabulary is in `CLAUDE.md`, "File naming"). The role is a dot suffix, like NestJS's `users.service.ts` and Go's own `*.pb.go`; an underscore suffix (`commit_entity.go`) was rejected for reading less like the stacks readers come from. Folders stay feature packages inside the layers: package-by-type folders (`services/`, `dtos/`, `interfaces/`) were rejected because a Go folder is a package, so they would stutter (`services.NotesBuilder`), risk import cycles and scatter each feature. Interfaces keep Go names without an `I` prefix, since the `.port.go` suffix already marks them, and the `notes` model stays one set of `.dto.go` types rather than an entity plus output-DTO pair that would duplicate seven types. |
| **The composition root is one file, `cli/app.module.go`, wired by hand** | `newAppModule` builds the use case and each `provide*` function one dependency, so the wiring reads like a NestJS module or an ASP.NET `Program.cs` while every service still takes its dependencies through its constructor. A DI library (`uber/fx`, `google/wire`, `samber/do`) was rejected as a second dependency that adds reflection or code generation for six ports; a separate `internal/bootstrap` package was rejected because the wiring needs the cli resolver, which prints notices, and splitting it out would need a new type only to carry those values across. |
| **Every package and layer under `internal/` has a README with a File map, checked by a test** | A reader from another stack should learn what a folder is for and where each kind of thing lives without opening its files, so each folder carries a short purpose paragraph and every entry grouped by role. The section is called "File map", the plain name for what it holds; "Navigation" was rejected as suggesting links to other documents. The READMEs replace the full directory map `CLAUDE.md` used to carry: that file sits in every session's context, so it now only points at them, and a reader loads the one folder map the task needs. A hand-kept list drifts, so `readme_sync_test.go` fails on a missing README, a missing or stale entry, or an entry under the wrong role group; generating the READMEs was rejected because the descriptions are written for a reader and a generator would either need hand-written text anyway or produce restated doc comments. |
| **Standard library first; `gopkg.in/yaml.v3` the one dependency** | Simplicity, security, and a trivial build/run story. The config is a hand-edited file, so YAML's comments and editor schema support outweigh the zero-dependency rule; a JSON config or a hand-written YAML subset were rejected. The config is decoded to `yaml.Node` first because nodes keep the line numbers that config errors report. |
| **A hand-written config JSON Schema, kept in step by a key-set test** | Editors (via `yaml-language-server`) autocomplete and flag the config only with a schema, but the Go validation stays the one judge of what is valid. Generating the schema from the structs was rejected: it would need a dependency or a reflection-based generator, and it could not express the `/pattern/flags` regex shape or the `skip`/`break`/`add_group` action forms that custom unmarshalers read. Go has no standard-library JSON Schema validator, so only the set of keys is tested; value rules (types, regex shape) are kept in step by review. It is published by path in the repository, so the URL for a release tag needs no release asset. |
| **Shell out to `git` rather than a Go git library** | Avoids a heavy dependency; matches the "use what's installed" philosophy. |
| **Golden-file tests for output** | Treats rendered Markdown as a contract; any change is a reviewed diff. |
| **Infer the GitHub repository from the git remote** | Keeps `github.repo` out of the config in the common case: the links work with no GitHub setting at all. |
| **One optional `github.repo` key (KTD11)** | The renderer only ever needed the GitHub *base URL*, so one key holds it; v1's `SHIPNOTES_GITHUB_REPO` env var maps to it unchanged, and the v1 `--github-repo` flag became `--github.repo=`. It accepts a URL, an SSH remote, or the bare `org/repo` (assumed `github.com`), parsed by `git.ParseGithubSpec`. It is **optional**: when neither the config, an override, nor the git remote yields one, the cli warns and writes the notes with every commit and pull-request `url` empty, which a template tests with `{{ if $commit.url }}`; a non-`github.com` host warns too (the links use GitHub's `/commit/` and `/pull/` scheme). An explicit but unparseable value is fatal, since the user named a specific repo. |
| **Opt-in link replacement rewrites the commit text, checked against GitHub with git alone** | The `github_markdown_links` preprocessor (originally `github.replace_pr_links` and `github.replace_hash_links`) turns `(#N)` and short hashes in each commit's `topic` and `body` into Markdown links, so every template, the built-in one included, prints them with no change. The JSON `topic`/`body` then carry Markdown; that is the point of the opt-in. A `replaces` list applied by a new template function, or a subject split into linkable parts, were rejected: both put link-building logic into every template. Existence is checked with plain git, no API token: GitHub publishes every pull request as `refs/pull/<N>/head` (one `ls-remote` per run, prompts off so an auth failure errors instead of hanging), and a commit counts when a fetched branch of the remote that points at the GitHub repository contains it, so a commit nobody fetched stays plain text. The rewrite runs after routing, so classification never changes. Because the setting promises GitHub links, a missing or non-`github.com` repository is fatal while it is on; it is checked in the cli resolver rather than at gate 3, which cannot see the inferred remote. `jira_markdown_links` adds a third pass in the same `linker`, for the commit's own ticket keys only (the ones the configured regexes found, never any `ABC-123`-shaped word), with no existence check: the key came from the commit, and a check would cost a Jira lookup per key for little gain. It needs `jira.enabled`, checked at gate 3. |
| **Every config key settable as a dotted-path flag, pre-scanned before stdlib `flag` (KTD9)** | Lets a run override any key with no file edit (CI, one-off JQL) — `--<dotted.path>=`, with `+=`/`^=` for lists. The cli takes these arguments out before `flag` parses the fixed per-run flags, so `flag` keeps its help and error handling, and an unknown dotted path is reported by gate 3 with the key named. The v1 flags (`--jql`, `--jira-*`, `--github-repo`, …) are removed and fail as unknown flags. Config resolution (`github.repo` parsing, shipped-ref and range-start inference) lives in the cli composition root (`cli/resolver.service.go`), which keeps `config` and `git` as independent sibling adapters. |
| **No config file is an error pointing at `shipnotes init`, not a built-in default** | Setup is explicit: a repository without `.shipnotes.yml` exits non-zero with the hint. `init <template>` writes an embedded template (`conventional`, `jira_simple`, `jira_conventional` or the fully documented `example`; `$schema` pinned to the release tag) to the repo root with `O_EXCL`, so it never overwrites either spelling of the config. It never edits `.gitignore`; it prints a hint to ignore `.shipnotes.local.yml`. This ends v1's zero-config promise. |
| **Groups come from ordered, config-driven routing rules, in a domain package `routing` (KTD2)** | v1 grouped by Jira status with two regexp flags as its only opinions; teams wanted their own sections (conventional-commit types, "has deployment steps", "not done"). A rule is a condition tree plus `add_group` / `skip` / `break` actions, run in config order. The engine imports only the standard library, so it sits in the domain; the config adapter walks the YAML tree and builds each rule's condition, the cli maps the actions into `Rule` values, and the engine never reaches into git or Jira. Early v2 had flat `git.commit_parsers` whose conditions were all ANDed, each with a `*_not` twin; any OR needed a duplicated rule and the key list doubled. `routing` replaced them with `and`, `or` and `not` and one regex per condition, and `preprocessors` gathered the three link settings in one place. Old keys are unknown keys with a pointer, not aliases: the branch was unreleased. |
| **One `Condition` interface, one file per condition, one registry** | Adding a condition used to touch the config struct, the schema, validation, the cli mapping, the domain rule and its match function. Now each leaf condition is one `Definition` in its own file in `routing/conditions`, listed in `registry.go`; the config's one rule walk (`config/rule_walk.go`) reads the registry for every leaf and never switches on a leaf key; it holds the only switch on `and`, `or` and `not`, so checking a rule and building it cannot drift apart (a repeated key once slipped through because they lived in different places). The combinators `and`, `or` and `not` live in `routing` itself: they hold other conditions, so they are grammar, not registry entries, and keeping them out keeps every entry the same shape. Preprocessors stay a closed list of two names with no registry: a registry for two entries is ceremony. |
| **The config schema stays hand-written; a test ties its conditions to the registry** | Generating the schema from the registry would be new machinery, and the project rule is that the schema and its Go twin change together. `TestSchema_MatchesConditionRegistry` fails when the schema's `condition_keys` and the registry differ on a key or value type, in either direction. Descriptions and the needs-Jira notes are kept in step by review, as for every other key. `+=`/`^=` work on whole rules only: appending inside a nested `and`/`or` was ruled out as overrides into a tree are hard to read. |
| **Regex literals are `/pattern/flags` (KTD13)** | One notation for every regex in the config, with the flags `i`, `m`, `s` mapped to RE2's `(?ims)`. Go's RE2 has no lookahead, so `(?!…)` is rejected at validation with a message naming the lookaround; `not:` covers what a negative lookahead would do. |
| **Overrides apply to the merged YAML tree, then three validation gates run one rule set (KTD3, KTD4)** | Applying env and flag overrides to the `yaml.Node` tree before decoding keeps one decode path and one validator for every layer. Gate 1 checks the committed file alone, so a bad shared config fails for everyone with its own line number; gate 2 adds the local file; gate 3 adds the overrides and the run-time requirements. Every problem names its gate, key path and source, so the user knows which layer to fix. |
| **`.env` keeps working, as an env override layer (KTD10)** | `LoadDotEnv` writes into the process environment, so v1 `.env` files keep working and a real env var still wins over the file. |
| **Jira is opt-in; credentials come from env files, not commands (KTD7, KTD8)** | Many repos want grouped notes without Jira; with `jira.enabled: false` the client is never built and no request is made. Secrets stay out of git through `env_files` (`.env.local`, `~/.env.local`, ...) or `.shipnotes.local.yml`. Credential commands (`*_command` run with `sh -c`) were dropped before 1.0.0: a committed config could run any command on the machine of whoever runs shipnotes, and fetching secrets is not shipnotes' job. A plain `jira.token` in the committed `.shipnotes.yml` warns. |
| **Ticket keys are extracted in the domain builder with configured regexes (KTD6)** | v1 hard-coded one `PROJ-123` pattern in the git adapter. `jira.commit_subject_regex` (default `/^[a-z]+-[0-9]+/i`) and the optional `jira.commit_body_regex` move the decision to config; the body regex is off by default because squashed-PR bodies name many tickets. The revert flags left `commit.Commit` (routing rules classify reverts); `IsAlreadyShipped` stayed, because deciding it needs git history outside the commit. |
| **The 1.0.0 release is a breaking major (KTD15)** | The config file replaces every v1 flag and the output layout changed, so no v1 invocation keeps working. |
| **`jira.filter.jql` as the sole release-ticket source (no `--ids`, no interactive prompt)** | One non-interactive, script-friendly input; JQL expresses both explicit key lists (`key IN (…)`) and richer selections (`fixVersion`, `project`). The Jira search reuses the existing `/search/jql` adapter. An empty value falls back to keeping every ticket in the commit range. |
| **Warn (don't fail) when `jira.filter.jql` matches no issues** | A zero-result query is valid but rarely intended, so the Jira adapter warns that the query matched nothing and the run continues. The builder distinguishes "no filter" (nil keys) from "filter matched nothing" (non-nil empty list: every ticket is outside the release) and warns about that consequence (`match_filter: false` on every ticket), since it owns the model. Each warning lives with the knowledge it uses: the credential advice for requested keys that loaded no tickets is the Jira adapter's (`LoadByKeys`), never the domain's. |
| **The v2 model replaces v1's; Markdown is a user template over the JSON output** | `notes.ReleaseNotes` is the JSON-shaped model; the v1 summary types (`SummaryData`, `StatusGroup`, `IssueView`) and the `StatusMatcher`/`CommitMatcher` gates are gone. JSON is one `notes.Renderer`, `encoding/json` with two-space indent and HTML escaping off. The Markdown renderer wraps it: it decodes the JSON text (`UseNumber`) into maps and lists and executes `markdown.template`, or the built-in template, on that, with `missingkey=error` and one extra function, `join`. Going through the JSON bytes guarantees the template sees `--format=json` exactly, `$schema` included; handing the template the Go structs would expose Go field names and a second contract. The earlier `view.go`, which flattened the model into pre-formatted rows with links and pipe escaping, was removed: links, per-group ticket indexes and ungrouped commits are in the model instead, so a template can lay out any grouping without computing it. `markdown.ParseTemplate` is shared with config validation (gate check of `markdown.template`, reporting the template's own line in the file), the one adapter-to-adapter import (`config` → `markdown`, acyclic). A YAML block scalar was chosen over a second YAML document for the template: in a raw document, Markdown `#` headings would be comments and a line starting with `{{` would parse as a flow mapping, and the local merge, gates, overrides and editor schema all work on one document. |
| **Read the cherry-pick link from the release branch, not from the commits in the range** | An issue already released out-of-band should not read as new work. The direction is the whole decision: git writes the `cherry picked from commit …` trailer on the **copy**, naming the original. In the workflow this serves — a fix lands on a development branch, is cherry-picked onto a release branch, and ships from there — the commit that later arrives in the reported range *is* the original and carries no trailer. Inspecting that commit can therefore never detect it; the only record lives in what the release branch says it took. So the lookup runs backwards: one `git log --grep` over `git.shipped_ref` collects every commit it claims to have copied, and anything in the range named there has shipped. That ref is required evidence, hence `git.shipped_ref`, defaulting to the repository's default branch. The whole ref is scanned rather than a slice of it because a copy can predate the range it was taken from, so any cutoff risks missing one. Costs: a pick made without `-x` is invisible, and a rewritten original breaks the link. The result is only a per-commit flag (`commit.Commit.IsAlreadyShipped`). A routing rule's `already_shipped: true` condition routes such commits (to a group, or `skip`), and `already_shipped: false` matches only new work, so the config decides what the notes do with them. |
| **Pair up duplicate commits *inside* the range, by trailer and by patch id** | The release-branch scan above covers only one shape of the workflow. The other has both copies in one range: a fix is applied to the release branch directly, ahead of the release, and the development branch is merged in afterwards — so the range holds the copy that shipped early *and* the original that came over with the merge. The backwards scan flags only the original, so the early copy would read as new work. So `markDuplicates` also pairs commits within the range, on two kinds of evidence, because they fail in different places: an `-x` trailer naming another in-range commit is an explicit link that survives a pick adapted around a conflict, and an identical `git patch-id` is content equality — the only signal left when the pick was made without `-x` (a web UI, say). Both members of a pair are flagged, not one: flagging a single side would leave that change looking like new work, while a genuinely new commit on the same ticket stays unflagged. Costs: one `git log --patch \| git patch-id --stable` over the range, streamed rather than buffered because a release diff can be large; it fails open like the release-ref scan. A merge commit has no patch of its own, so it can never pair with anything. A reverted-then-reapplied change also shares a patch id with its original without being a copy, so a patch-id group with a member named by an in-range `This reverts commit …` line is skipped. Deliberately out of scope: a copy sitting *behind* the range start with no `-x` trailer — finding it would mean computing patch ids over the release ref's whole history, and `git cherry` cannot substitute because the range-start ref is an ancestor of `HEAD`, so its symmetric difference is empty. |
| **Status-specific Jira API error messages with Jira's own detail** | `infrastructure/jira` parses the error body (`errorMessages`) and tailors the "Possible causes / Troubleshooting" guidance per HTTP status (400 → JQL, 401 → credentials, 403 → permissions, 404 → endpoint, 429 → rate limit), so a malformed JQL points at the query instead of generic credential advice. |
| **Release via GoReleaser + GitHub Actions, driven by `const version` in `main.go`** | Reproducible cross-platform binaries with checksums, with no hand-built release steps; the tooling is CI-only and adds no runtime dependency. The version lives in the code rather than in a hand-pushed tag, so the commit that bumps it *is* the release: a push to `master` carrying a version with no tag yet makes the workflow tag `v<version>` and publish, and a version that is already tagged makes it exit. |
| **Tickets outside `jira.filter.jql` stay in the notes; a routing condition routes them (no `jira.filter.group`)** | A template showing "ticket, then its commits" needs every ticket, so dropping outside tickets forced template hacks, and a group forced in before routing was a second, hard-coded routing path. Each ticket now carries `match_filter`, and `ticket_filter_match: false` (any ticket on the commit outside the result) routes the commit through the ordinary routing rules, so one mechanism does all routing. With no JQL set every ticket counts as returned, so that rule matches nothing and the Jira templates stay valid. The old key fails validation with a pointer to the condition. |
| **No title or metadata; `## Changelog` with `###` groups** | The built-in template (and every template `init` writes) opens with `## Changelog`; each group and "Ungrouped" render as `###` under it, and "Missing tickets" is a sibling `##`, since it reports Jira tickets no commit carries rather than changes. There is no h1, generated date or repository line: the notes are usually pasted into a GitHub Release or a larger changelog that has its own title and context, where an h1 and metadata are noise. `generated_at` and `repository_url` stay in the model and the JSON, so a user template can still print them. Rejected: the earlier `# Release notes` h1 with Generated/Repository lines and `##` groups (a standalone-document layout that duplicated the host page's title). No `---` rules: a heading already reads as a section break. |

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
| A package: add / remove / rename, or move responsibility between packages | §5 Building block view (and the `README.md` of the layer folder that holds the package) |
| A file or sub-folder under `internal/`: add / remove / rename / change its role | That folder's `README.md` File map (`readme_sync_test.go` checks it) |
| A **port** (a `*.port.go` interface in `domain/*` or `application/`) or its adapter | §5 (Level 2 port/adapter tables) |
| The end-to-end flow / order of steps in `application/generate_notes.service.go`, `cli/cli.controller.go` or `cli/app.module.go`, or a component on the sequence diagram | §6 Runtime view, including its sequence diagram |
| Runtime requirements, build command, or configuration (env vars, `.env`, inference) | §2 Constraints, §7 Deployment, §8 Crosscutting |
| Add or remove a dependency (`go.mod`) | §1 (goal 2), §2 Constraints, §9 Decisions |
| A significant design decision or trade-off (an ADR), wherever it was made | §9 Architecture decisions |
| The output contract (template / golden files) | §1 (goal 3), §10, §11 |

If a change makes a statement here false, fix the statement — a drifted architecture doc is worse than none. Keep edits surgical: change the affected rows/sections, not the whole document.
