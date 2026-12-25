# Architecture: shipnotes

This document tells a maintainer what the code does not show: the shape of the whole, the reasons and the traps. The format is arc42 (light), a short form of the [arc42](https://arc42.org) template. The docs of each module and item (`just doc`) describe the details.

> [!IMPORTANT]
> **Keep this document in sync with the code.** A change that crosses a boundary named in [§12](#12-keeping-this-document-in-sync) updates this file in the same commit. A change inside one module does not need it.

---

## 1. Introduction and goals

shipnotes generates release notes from git history as Markdown or JSON. Ordered rules in `.shipnotes.yml` sort each commit into groups. With Jira on, each commit is linked to its tickets.

**The main use:** a developer or a CI job runs `shipnotes` in a repository and gets a `SHIPNOTES.md` with everything from the last release tag to `HEAD`.

**Quality goals, the most important first:**

| # | Goal | In practice |
|---|------|-------------|
| 1 | **Stable contract** | These parts change only in a major version: config keys, flags, `SHIPNOTES_*` variables, JSON output and exit codes. Golden files lock the output byte for byte. |
| 2 | **No opinion about workflow** | Commit types, groups and "done" statuses exist only in the config. The defaults have no groups and no rules. |
| 3 | **Nothing disappears in silence** | A commit without a group is under "Ungrouped", a skipped one is in the JSON output, and the console names what a run guessed. |
| 4 | **Easy to run** | One binary that needs only the `git` command, and the network when Jira is on. |
| 5 | **Safe to change** | Claude Code owns the code, so strict automatic checks must find what the compiler does not. |

## 2. Constraints

- **Rust, edition 2024,** with the one stable compiler that `rust-toolchain.toml` pins.
- **A fixed list of dependencies** (§9). Another one needs a decision first.
- **No unsafe code, and no panic at runtime.** Lints in `Cargo.toml` check both. Even a broken embedded file is an error with a message.
- **Permissive licenses only,** as `deny.toml` lists them.
- **The release build runs on macOS** (§7).

## 3. Context and scope

```mermaid
flowchart LR
    User(["User or CI<br/>arguments, config"]) --> Shipnotes["shipnotes<br/>one binary"]
    Shipnotes --> Output[/"SHIPNOTES.md<br/>or SHIPNOTES.json"/]
    Shipnotes -->|"local process"| Git[("git command")]
    Shipnotes -.->|"HTTPS, read-only,<br/>when jira.enabled"| Jira[("Jira REST API")]
```

| Partner | What goes in and out |
|---------|----------------------|
| The user | In: arguments, and saved notes or a template for `shipnotes render`. Out: the notes in a file or on stdout. Every message goes to stderr. |
| The config | In: the built-in defaults, `.shipnotes.yml`, `.shipnotes.local.yml`, env files, variables and flags (§8). |
| A git repository | In: commits, refs, remotes and patch ids. shipnotes writes nothing to it. Git can use the network to list tags and pull requests. |
| Jira (opt-in) | In: tickets, the result of the filter query, and the list of fields when `jira.fields` is set. |

## 4. Solution strategy

- **Read everything, then compute, then write.** The outer modules read git and Jira. The domain makes one model, `ReleaseNotes`, from plain values. A renderer writes it.
- **The JSON document is the center.** The Markdown template reads that document and nothing else, so `shipnotes render` can start from a saved one.
- **Modules by feature, in one crate.** A test keeps I/O out of the domain modules.
- **One definition for each fact.** The defaults are in one YAML file, the JSON Schemas come from the Rust types, and one table defines all routing conditions.
- **Tests on real things.** Git tests use real repositories, Jira tests a local HTTP server, and the end-to-end tests the built binary.

## 5. Building block view

```mermaid
flowchart LR
    Main["main.rs"] --> Cli["cli"]
    Cli --> Adapters["config, git, jira, render"]
    Cli --> Domain["commit, issue, routing, notes"]
    Adapters --> Domain
```

| Module | Holds | Layer |
|--------|-------|-------|
| `commit` | A commit, its shipped evidence and the trailer rules | domain |
| `issue` | A loaded Jira ticket | domain |
| `routing` | Regex literals, conditions, rules and the classification of a commit | domain |
| `notes` | The model of the notes, its builder, the links and the release gate | domain |
| `config` | The layers, overrides, env files, validation and the typed config | outer |
| `git` | The adapter for the `git` command | outer |
| `jira` | The Jira REST client | outer |
| `render` | The JSON and Markdown output, and the reader of saved notes | outer |
| `cli` | The arguments, the wiring and the commands | outer |

A domain module uses no outer module, no `tokio` or `reqwest`, and no `std::env`, `std::fs`, `std::net`, `std::process` or terminal stream. `tests/layering.rs` checks this, also for the tests inside a domain module. A module is domain unless `OUTER_MODULES` in that test names it.

The outer modules know each other in two places only: `config` calls the template check of `render::markdown`, and `jira` takes its connection and fields from `config`. Only `cli` connects the rest.

### Config

`config::Layers::read` parses and merges the defaults, `.shipnotes.yml` and `.shipnotes.local.yml`. `Layers::finalize` adds the env files, the variables and the flags. All layers merge into one tree in which each value keeps its source, and one decoder reads that tree.

| File in `src/config` | Holds |
|--------|-------|
| `tree.rs` | The tree of values with their sources, the YAML and JSON input, and the merge. Only this file knows the YAML parser. |
| `overrides.rs` | The variables and the flags, and the operators `=`, `+=` and `^=` |
| `environment.rs` | The env files and the `${NAME}` references |
| `decode.rs`, `decode/routing.rs` | The decoder from the tree to the typed config, with every validation rule |
| `model.rs` | The typed config. Its doc comments are the descriptions in the schema. |
| `schema.rs` | The JSON Schema, and the list of keys that an override can set |

`templates/default.yml` holds the defaults and describes every key. There, a line that starts with `#` and no space begins an example, and the lines of its list below it have more than one space: a test turns all of them on and loads the result, and another test checks that every key is there.

### Git

`git::Repository` is the one way to the `git` command. `Repository::log` reads the range, the cherry-pick trailers on the shipped ref and the patch ids at the same time. `git::GithubIndex` tells which pull requests and commits exist on GitHub.

- **A name is checked before git gets it.** `src/git/refs.rs` accepts no name that starts with `-`, so git cannot read a ref or a remote as an option. `src/git/remote.rs` does the same for a host before `ssh -G` gets it.
- **Missing evidence is not an error.** Only the read of the range can make `Repository::log` fail. The caller must show which shipped ref it uses, because a wrong one finds nothing in silence.
- **The tests hide the developer's setup.** `isolate` in `src/git/tests.rs` removes the git and SSH settings and the variables of a git process around the tests.

### Jira

`jira::Client` is the one way to the Jira REST API. One call of `Client::load` for each run returns the tickets with the given keys and those that the filter query matches, with the configured fields as text.

- **A missing ticket is not an error.** Jira leaves out a ticket that the account cannot see, so wrong access can look like an empty result. The caller must warn.
- **One bad key can fail the run.** When Jira answers a batch with status 400, the error shows its reason and the first keys.
- **A moved ticket comes back under its new key,** so the old key in a commit stays without a title.
- **A configured field never stops the run.** `src/jira/fields.rs` finds each entry of `jira.fields` by its ID, then by its exact name, and makes one text of each value. The caller prints the problems as one warning, also when the load fails.
- **A rate limit is a pause for all requests.** `src/jira/pause.rs` decides how long it is and when to give up. The caller runs `Client::paused` beside `Client::load` to tell the user.
- **Messages are safe to print.** They hold no token, no password of `jira.base_url` and no web page. `src/jira/error.rs` has all the texts.

### Notes

`notes::build` is a pure function from the commits, the `Settings` and, with Jira on, a `Jira` value with everything loaded. It routes all commits first, because shipped evidence can name any of them, and then fills the model. The gate failures are part of the model.

`notes::Linker` changes references into links after that, on the finished notes. For GitHub it lists the candidates, the caller asks `git::GithubIndex` which of them exist, and the linker then changes the texts.

### Render

`render::json::render` writes the model, and `render::markdown::render` runs the template on the same value, so the two cannot differ. `render::markdown::check` finds syntax errors and Go templates before any work. The errors name the line in the template, and the caller adds where the template is from. `render::json::read` reads a saved document.

### Command line

`main.rs` starts the `tokio` runtime, prints the error with its causes, and turns the result into the exit code. `cli::run` does the rest.

| File in `src/cli` | Holds |
|--------|-------|
| `args.rs` | The arguments, the help text and the config overrides. A new command is one entry of `Command`, and one arm in `cli::run`. |
| `generate.rs` | The command without a name, from the config to the release gate |
| `init.rs` | `shipnotes init`. A new template is a file in `templates/`, one entry of `Template` and a golden file. |
| `render.rs` | `shipnotes render`, without git and Jira |
| `inputs.rs` | The repository folder, the config, the GitHub repository, the shipped ref and the range, with a notice for what git had to guess |
| `tickets.rs` | The Jira requests of a run, and the warnings about them |
| `output.rs` | The writes to stdout and to a file. A file is written in place, so links and permissions stay. |
| `console.rs` | The messages and their colours. Colours need a terminal and no `NO_COLOR`. |
| `clock.rs` | The time of the run in RFC 3339 |

## 6. Runtime view

Start to read at `run` in `src/cli/generate.rs`.

```mermaid
flowchart LR
    A[arguments] --> B["config<br/>(3 validation gates)"] --> C["range and<br/>shipped ref"] --> D["git log with<br/>shipped evidence"]
    D --> E["Jira tickets,<br/>when enabled"] --> F["build the notes:<br/>route, order, gate"] --> G[preprocessors]
    G --> H["render Markdown<br/>or JSON"] --> I["write a file<br/>or stdout"] --> J["report the gate,<br/>exit code"]
```

The same run by module. Keep this diagram at one participant for each component and one arrow for each action.

```mermaid
sequenceDiagram
    autonumber
    actor User
    box outer
        participant Cli as cli::generate
        participant Inputs as cli::inputs
        participant Config as config::Layers
        participant Git as git::Repository
        participant Jira as jira::Client
        participant Render as render
        participant Output as cli::output
    end
    box domain
        participant Notes as notes
        participant Routing as routing::classify
    end

    User->>Cli: shipnotes [ref] [options] [--key=value]
    Cli->>Inputs: load_config
    Inputs->>Config: read, finalize (gates 1 to 3)
    Config-->>Cli: Config with built rules
    Cli->>Inputs: repository_url, run_record
    Inputs->>Git: remote, default branch, newest reachable tag, hashes
    Inputs-->>User: a notice for each guess (stderr)
    Inputs-->>Cli: the run record
    Cli->>Git: log (range, shipped-ref trailers, patch ids)
    Git-->>Cli: commits with shipped evidence
    opt jira.enabled
        Cli->>Jira: load (ticket keys, jira.fields, jira.filter.jql), through cli::tickets
        Jira-->>Cli: tickets, keys that the query matched, field problems
    end
    Cli->>Notes: build(commits, settings, jira)
    loop each commit
        Notes->>Routing: classify(rules, commit)
        Routing-->>Notes: groups, tags, failures, skip, steps
    end
    Notes-->>Cli: ReleaseNotes with gate failures
    opt github_markdown_links
        Cli->>Notes: Linker: candidates
        Cli->>Git: GithubIndex: which of them exist
        Cli->>Notes: Linker: link_github
    end
    opt jira_markdown_links
        Cli->>Notes: Linker: link_tickets
    end
    Cli->>Render: JSON, or the template on the same value
    Render-->>Cli: text
    Cli->>Output: write a file, or stdout for -o -
    Cli-->>User: the path, then each gate failure (stderr). Exit code 0, 1 or 2
```

`shipnotes render` uses the same config and renderer:

```mermaid
sequenceDiagram
    autonumber
    actor User
    participant Cli as cli::render
    participant Config as config::Layers
    participant Render as render
    participant Output as cli::output

    User->>Cli: shipnotes render notes.json [--template FILE] [-o FILE]
    Cli->>Config: read, finalize (all 3 gates)
    Config-->>Cli: markdown.template, unless --template names a file
    Cli->>Render: json::read (strict, checks the major version of $schema)
    Render-->>Cli: ReleaseNotes
    Cli->>Render: markdown::render
    Render-->>Cli: Markdown
    Cli->>Output: write a file, or stdout for -o -
    Cli-->>User: the path (stderr). Exit code 0 or 1
```

- **The notes are written before the gate is reported,** so exit code 2 always leaves complete notes.
- **A signal stops the run at any point.** `cli::run` waits for the command and for the signal at the same time, and drops the command when the signal comes. That kills the git processes. Work that can take long without an `await` (a template, reading stdin, a write) runs on its own thread.

## 7. Deployment view

- **Runtime:** one binary for Linux (static), macOS 13 or later, and Windows 10 or later, each on amd64 and arm64. It needs `git` on the `PATH`. The defaults, the templates of `init` and the built-in Markdown template are in it.
- **Version:** it is in `Cargo.toml`. A version that ends in `-dev` has no tag, so its schema URLs point at `master`.
- **Crate:** `include` in `Cargo.toml` lists what the package holds: `src`, the templates, the README and the license. A file that the code embeds must be in that list.
- **Release:** the owner pushes a `v*` tag, and nothing else publishes. GoReleaser builds six archives with `checksums.txt` for the GitHub release, and shipnotes writes the text of the release itself.
- **Archives:** `.goreleaser.yaml` describes them. `just snapshot` builds them on macOS and publishes nothing. Their names then have the version of the last tag, not the one in `Cargo.toml`.
- **Workflow:** `.github/workflows/release.yml` checks the tag and the code, publishes the archives with the notes, and then the crate. The two release rows with (#86) in §9 have the reasons.
- **CI:** `.github/workflows/rust.yml` runs on every push to `master` and `v2-rust`, and on every pull request (§10).

## 8. Crosscutting concepts

- **Layers of the config,** from the lowest to the highest: `templates/default.yml`, `.shipnotes.yml`, `.shipnotes.local.yml`, variable, flag. An env file adds variables, and a real variable wins over it. The config is checked at three gates: the main file over the defaults, with the local file, and with everything. Only the last gate requires values and refuses what needs Jira while Jira is off.
- **Guesses are printed.** The GitHub repository, the shipped ref and the range start come from git when the config does not set them. A wrong guess is valid and finds nothing, so the console names the ref and the tag, and the JSON output records them with their source.
- **Evidence, not opinion.** Already-shipped detection reads only what git recorded: trailers and patch ids. It gives each commit its evidence, and a rule decides what that means. It finds nothing when a team never lands a change twice.
- **Errors:** one `thiserror` enum for each module, and `anyhow` only in `main.rs`. A message tells the user what to do. A config problem names the key and its source.
- **Secrets:** a config problem never shows a value, the token has no debug output, and an error message shows no credentials from a URL. `tests/cli/jira.rs` checks that the token is in no output and in no file.
- **Text of other people is data.** A commit message can hold anything, so it is never template code, and never the end of a record. Only a commit hash from it becomes an argument of a command (`github_markdown_links`), and `is_hash` in `src/git/refs.rs` checks it first.
- **Concurrency:** one thread runs the async code. Git reads run at the same time, and so do Jira requests. The results have a fixed order that does not depend on which answer came first. The pure code interprets them after all are there.
- **Output:** renderers compute nothing. A value that a template needs goes into `notes::model`. `CLAUDE.md` has the rules for the model and for templates.

## 9. Architecture decisions

A number such as (#59) is the GitHub issue with the discussion. "Version 1" is the Go program that shipnotes was before 2.0.

### Product and contract

| Decision | Rationale |
|----------|-----------|
| **Version 2 is a rewrite in Rust (#59)** | Claude Code owns the code, so strict automatic checks must catch what the compiler cannot. The work happens on one branch, `v2-rust`, which reaches `master` through one final PR. Rejected: one PR per ticket into `master`, which would mix two unfinished versions there. |
| **The contract of version 1 stays, except three parts (#59, #88)** | Config key names and nesting, flags, variables, the JSON output and the exit codes do not change. The template language, the regex engine and the wording of messages do. |
| **A config of version 1 works, but its Go template stops the run with an error (#59, #70, #88)** | The keys and the YAML are the same. A config that `init` of version 1 wrote can have a Go template, so the message says to remove it or to write it again in `minijinja`. A repository never gets wrong notes. Rejected: a converter and a migration guide. |
| **Every decision of a run is data in the JSON output (#34)** | "Found nothing" looked the same as "configured wrong" (see `docs/solutions/logic-errors/`). So the output has `run` (the range, the shipped ref, and where each came from), `rules`, `routed_by` and `shipped_evidence` of each commit, and `skipped_commits`. Rejected: an `explain` command in the same change. It can come later and read this data. |
| **A skipped commit has its own map, which is always written (#34)** | `commits` keeps its meaning, so a template over it does not change. The skipped commits have raw text and no tickets or groups. Each hash is in exactly one of the two maps. Rejected: a `skipped` flag inside `commits`, which breaks user templates. |
| **The release gate is a `fail` action plus a `fail_on` list (#35)** | A rule sees one commit, so `fail` covers what a commit shows, and `fail_on` covers the whole run (`missing_tickets`, `ungrouped`). Rejected: only one of the two (`fail` cannot express missing tickets, and `fail_on` would be a second condition language), a separate flag, and a warn-only mode (`--fail_on=[]` does it). |
| **A commit that fails the gate is never dropped by `skip` (#35)** | The commit that blocks a release must be visible, and every `gate_failures[].commit` must be a key of `commits`. `fail` stops no rule. Actions run in order, so a `fail` after a `skip` has no effect. Rejected: `fail` that stops like `skip`, which could hide groups. |
| **Exit code 2 means "gate failed, notes written" (#35)** | CI can tell a blocked release from a broken tool. The notes are written first. Rejected: exit code 1 for both, and failures only on the console. |
| **The notes go to the output, and every message to stderr** | `-o -` then works in a pipe, with one code path for messages. `--help` and `--version` go to stdout, because the user asked for them. Rejected: a `--stdout` flag, finding a pipe automatically, and silence with `-o -`. |

### Config files and overrides

| Decision | Rationale |
|----------|-----------|
| **YAML only, read with `saphyr-parser` (#88, reverses #59)** | People read and write a tree of rules more easily in YAML, and a config of version 1 stays valid. The files are `.shipnotes.yml` and `.shipnotes.local.yml`. Both can end in `.yaml`, and both endings of one file together are an error. The parser gives events with lines, and `src/config/tree.rs` builds the tree from them. Rejected: TOML (it was in v2 before the release, and nested rules were hard to read), both formats side by side (two sets of documents and tests), `serde_yaml`, its forks and `serde-saphyr` (`serde` stops at the first error and loses the source of each value, and `serde_yaml` is deprecated), and JSON and JSONC (no multi-line strings for templates). |
| **YAML is read as version 1 read it, except where that hid a mistake (#88)** | The key decides the type of a text without quotes, so `last_ref: 1234567` is a string, and `yes`, `no`, `on` and `off` are Bools for a Bool key. A repeated key is an error, and a merge key (`<<`) is an unknown key. New errors: a second document (version 1 dropped it in silence), a backspace in a regex (`"\b"` in double quotes means one), and a `null` as the name of a group or a project, as the value of an action or as a Jira field. The parser also refuses two layouts inside brackets that version 1 took: a line that is not indented more than its key (except the closing bracket), and a tab as indentation. A syntax error, a wrong alias and a second document stop the parser, so they hide the problems after them. |
| **An alias copies its value, up to a limit (#88)** | Version 1 took aliases, for example to share a list of actions, so to refuse them would break configs. A few lines of nested aliases can fill the memory, so all copies of a file together have at most 100,000 bytes. Lists and maps nest at most 128 levels, because each level uses the stack. Rejected: no aliases, and a limit on their number (one alias can copy a long text). |
| **An embedded default config is always the lowest layer (#45)** | `templates/default.yml` is the one source of the defaults and the reference of all keys. Code holds no default. Rejected: loading it only when no config exists, which would keep defaults in code for every other run. |
| **The defaults have no groups and no rules (#45)** | A repository without a config gets one list of all commits, and a notice that names `shipnotes init`. Rejected: the `conventional` rules as defaults, which would be an opinion about commit types. |
| **One tree with the source of each value, read by one hand-written decoder (#70)** | A problem in a merged value still names its line, variable or flag. The decoder goes on after a problem, so one run shows all of them, and it builds the rules and regexes directly. Problems are sorted by layer and line. Rejected: `serde` on the merged files, which stops at the first error and loses the source. |
| **Three validation gates with the same rules (#70)** | A bad shared config fails for everybody with its own line. The local file and the overrides are checked after it, so the user knows which layer to fix. |
| **A config problem never shows the value (#70)** | A token in the wrong key must not reach a CI log. For the same reason a YAML syntax error shows only its line and the message of the parser, which has no text of the file. After an update of the parser, check its messages again. Rejected: hiding only the values of overrides, because a `${NAME}` reference brings a variable into a file value. |
| **Every key is also a variable and a dotted flag, and the list of keys comes from the schema (#70, #74)** | A new key gets both with no list to edit. `+=` and `^=` extend a list, but only whole rules, because an override into a tree of conditions is hard to read. `cli::args::parse` takes these flags out before `clap` reads the rest, because `clap` cannot know them. Rejected: a hand-kept list of keys, and an option for each key. |
| **`""`, `null` and `[]` clear a value of a lower layer (#70, #88)** | An empty string and a `null` count as "not set" for every optional key. An empty map changes nothing, and neither does a `null` over a map: it is a section with every key in a comment. A list item without a value is skipped for the same reason. A Bool override is `true` or `false` in any case. An empty one means false, because CI systems pass a missing setting as an empty variable. |
| **Env files are read into a map, not into the process environment (#70)** | `std::env::set_var` is unsafe in Rust 2024, and the crate forbids unsafe code. The environment is an argument of the config loader, so its tests are pure. The price: git and the HTTP client do not see these variables, such as `HTTPS_PROXY`. A `${NAME}` reference in `env_files` is an error, because these files are read before references expand. |
| **Jira is opt-in, and its credentials come from the environment** | Many repositories want groups without Jira. A token in the committed file gives a warning, and a `${NAME}` reference does not. Rejected: config keys with a command that prints the secret, because a committed config could then run any command. |
| **`init` writes a template that repeats no default (#81)** | A copied default would stay in the repository when a new version changes it, so a test compares each template with the defaults. `default` itself is not a template, for the same reason. In version 1, `conventional` had its own copy of the Markdown template, which wrote the heading "Ungrouped" also when no commit is in a group. Rejected: such a copy. |
| **`init` never replaces a config (#81, #88)** | It writes `.shipnotes.yml`. An existing `.shipnotes.yml` or `.shipnotes.yaml` stops it, also when that is a link to nothing. It never edits `.gitignore`. |
| **The GitHub repository is optional and inferred from the git remote** | Links then need no setting. `github.repo` takes a URL, an SSH remote or `org/repo`. Without a repository the run warns and leaves each URL empty. A value that cannot be parsed is an error, because the user named it. |

### Routing

| Decision | Rationale |
|----------|-----------|
| **Ordered rules with a tree of conditions and a list of actions** | Teams want their own sections, and one mechanism does all sorting. Rejected: a flat list of conditions with a negated twin for each, where every "or" needs a second rule. |
| **One table defines every condition (#69)** | An entry of `DEFINITIONS` in `src/routing/condition.rs` holds the key, the description, the need for Jira, and the value type with its test function. The validation, the schema and the evaluation read the same entry, so the compiler rejects an incomplete condition. `and`, `or` and `not` are grammar, not entries. Rejected: a trait object per condition (a file for one line of logic), and an enum variant per condition (a second list of keys). |
| **Regexes are `/pattern/flags` with the Rust defaults (#59)** | One notation for all regexes, with the flags `i`, `m` and `s`. `\w`, `\d`, `\s` and `\b` know Unicode, where version 1 knew only ASCII. Some patterns change their meaning without an error: in a class, `&&`, `--` and `~~` are operators and a plain `[` starts a nested class, and `\<`, `\>` and `\b{start}` are word boundaries. The tests of `src/routing/regex_literal.rs` show these patterns. There is no lookahead, and its error message says so: `not` does that work. |
| **The id of a rule is its `name`, else `routing[<index>]` (#34)** | `rules` and `routed_by` need a stable key. A name cannot look like an index, and it is unique. Rejected: a required name, only positions (they move when a rule is added), and a hash of the content. |
| **A `tag` action labels commits, shown as `<kbd>` (#44)** | Groups put a commit in a section, and tags mark what many sections share. Each ticket has the tags of all its commits. A tag has only lowercase letters, digits, `_` and `-`, because templates write it into HTML without escaping. Rejected: free text, a top-level index of tags (no template needs it yet), and tags on skipped commits. |
| **Tickets outside `jira.filter.jql` stay in the notes, and a rule routes them** | Each ticket has `match_filter`, and `ticket_filter_match = false` finds its commits. Without a query every ticket counts as returned, so the rule does nothing. Rejected: dropping these tickets (a template then has gaps), and a config key for their group (a second way to route). |

### Git and shipped work

| Decision | Rationale |
|----------|-----------|
| **Call the `git` command (#59)** | It respects the user's SSH and credential setup. Rejected: `git2` and `gix`. |
| **Git runs with fixed options, and never asks for a password in the terminal (#71)** | Every process starts in `src/git/command.rs`. The options undo user settings that make patch comparisons wrong in silence: some hide copies, and `diff.suppressBlankEmpty` can give different changes one patch id. `GIT_TERMINAL_PROMPT=0` makes git fail with its reason. Credential helpers, askpass programs and SSH still work, and the last two can still ask. Other variables such as `GIT_DIR` pass through. Rejected: a trait for the process runner, because the tests use real repositories. |
| **`git log` separates commits with NUL bytes (#71)** | A message cannot have a NUL byte, so no message can look like the start of another commit. Version 1 split at lines that start with `commit <hash>`. In the history of `git/git` and `ansible/ansible` it cut such messages, or added a commit that is not in the range. Rejected: the text format of `git log`. |
| **An author without an email is listed (#83)** | git allows an empty email, and `curl/curl` has such commits. Version 1 dropped the author. A `Co-authored-by: Name <>` line is still ignored: a person typed that text, and git did not record it. |
| **Read the cherry-pick link from the release branch** | Git writes the `cherry picked from commit` trailer on the *copy*, naming the original. A fix that was picked to a release branch arrives in the range as the original, with no trailer. So the only record is on the release branch, and one `git log --grep` over all of `git.shipped_ref` collects it. A copy can be older than the range, so any cutoff could miss one. Limits: a pick without `-x`, a trailer with a short hash, and an original that was rewritten are not found. |
| **Pair up duplicate commits inside the range** | When a fix goes to the release branch first and the development branch is merged later, both copies are in the range. A trailer inside the range survives a pick that changed around a conflict, and an equal `git patch-id` finds a pick without a trailer. Both copies get the flag, because each is listed on its own. A group with a commit that the range reverts is left alone: that is a change that came back. Not found: a copy before the range start without a trailer, which would need the patch ids of the whole history. `git cherry` cannot help, because the range start is an ancestor of `HEAD`. |
| **The evidence is on the commit, and the flag comes from it (#34)** | The two cannot disagree. Each entry has the method and the hash of the other commit. Rejected: a Bool with a side table. |
| **Pairs of a revert and its commit are not in the notes** | Reverts only stop the patch-id pairs. A template cannot show "reverted by" yet. That needs its own ticket. |

### Jira requests

| Decision | Rationale |
|----------|-----------|
| **The config has the regexes that find ticket keys** | `jira.commit_subject_regex` has a default, and `jira.commit_body_regex` has none, because the body of a squashed pull request names many tickets. |
| **`jira.filter.jql` is the one source of the release's tickets** | JQL covers a list of keys and a version alike, and it works without a person. A query with no result is a warning, not an error. Rejected: a flag with ids, and a prompt. |
| **One call loads everything, and the requests run at the same time (#58, #76, #77)** | `Client::load` gets the keys of the commits, `jira.fields` and the query. The query asks only for keys, 5000 a page, which is the maximum that Jira documents for such a search. The tickets that only the query knows are loaded after it. At most five requests for tickets run at a time: Jira Free allows 25 a second for one endpoint, so with about 0.2 seconds for an answer (an assumption) more would mostly wait. Rejected: one query with `OR` (nothing tells which tickets the filter matched) or with `AND` (it drops the others), a config key for the limit, two calls of the caller, and the `futures` crate. |
| **A rate limit pauses all requests of the run (#58)** | On status 429, and on 503 with `Retry-After`, no request starts until the pause is over. It lasts as long as the header says, but at least 1 second, doubled for each retry. After 4 retries, or when Jira asks for more than 60 seconds, the run fails and says which: a CI job must not hang for the hourly quota. Rejected: a pause for one request alone, an HTTP date in the header (Atlassian documents only seconds), and random extra time. |
| **The client prints nothing (#75)** | It returns tickets or an error, and the caller shows progress and warnings. So requests at the same time cannot mix their messages. Rejected: a reporter inside the client. |
| **The client follows redirects itself, and only on the same site (#75)** | The token goes only to the site in `jira.base_url`, or to its `https` version. Any other redirect is an error that names the new site, so a move or a login page is clear at once. Rejected: the redirects of `reqwest`, and following none, which breaks a config that works. |
| **An error explains its HTTP status with Jira's own detail** | Status 400 points at the query, 401 at the credentials, 403 at the permissions. Generic advice sent users to the wrong place. |
| **Configured fields become one text each, and a problem only warns (#43, #77)** | Teams give fields such as "Flagged" their own meaning, so shipnotes gives them none. `jira.fields` is a list, because the order is part of the output. Values are read from their raw JSON, so a long number keeps its digits, and a value that cannot be parsed blanks one field and not the whole answer. Rejected: lists as values (every template would loop), a hard-coded flag, `serde_json::Value` (it rounds long numbers), and the `arbitrary_precision` feature (it changes numbers in the whole crate). Not yet there: rich text, and conditions on these fields. |
| **`reqwest` with `rustls`, `aws-lc-rs` and the certificates of the system (#67)** | A company's own CA works when the system trusts it. A Linux system without CA certificates cannot build the client at all, so it is built only when Jira is on. Rejected: `ring` (one more dependency and setup code), bundled roots (they ignore a company's CA), and `native-tls` (OpenSSL on Linux). |
| **`src/jira.rs` reads the proxy variables itself (#67)** | `HTTP_PROXY`, `HTTPS_PROXY` and `NO_PROXY` work as in version 1. `reqwest` alone would also read `ALL_PROXY` and send loopback addresses to the proxy. Known differences: `NO_PROXY` ignores an entry with a port, and `*` does not cover an IP address. The code turns `socks5://` into `socks5h://`, because `reqwest` alone would look up the host on this machine, and maybe only the proxy knows it. |

### Notes and output

| Decision | Rationale |
|----------|-----------|
| **The builder is a pure function, and the caller loads the tickets (#72)** | The domain needs no trait and no async, and the tests no fake client. The price is that the ticket patterns run twice over each commit. Rejected: ports for Jira and GitHub inside the builder. |
| **The template reads the JSON document, and nothing else** | There is one contract for templates, `jq` and other tools, and the model holds every link, order and grouping. Rejected: a separate view for the template, which would be a second contract. |
| **Templates use `minijinja` with few features (#59, #73)** | An undefined key is an error, so a typo leaves no gap. The features are `builtins`, `debug`, `macros` and `serde`. A template is one text: it cannot load another one or read a file. No filter is added. `trim_blocks` and `lstrip_blocks` are off, so the text of the template shows where a blank line goes away. The last line break stays. A template cannot read `$schema`, because `$` is not valid in a name. `set_debug(true)` makes an error name the undefined key. A release build has it off by default, so `Cargo.toml` builds `minijinja` without `debug_assertions` for the tests too, and they see the same texts as a user. |
| **Every gate checks the syntax of the template, and the render checks the rest (#73)** | A wrong template stops the run before git and Jira. The line is the one inside the template, because a YAML string has no fixed relation to the lines of the file. An unknown filter or key fails only in the render. Rejected: the unstable syntax tree of `minijinja`, and a trial render of invented notes (it misses branches, and can refuse a valid template). |
| **A Go template is found by what fails, not by a pattern alone (#73)** | `{{ run .range_end }}` is valid `minijinja` and looks like Go, so a pattern never refuses a template. It only adds the explanation when `minijinja` fails, or when the template reads a variable `end`. |
| **The built-in template opens with `## Changelog`, with no title or date** | The notes are usually pasted into a GitHub release that has its own title. Without groups, the commits are one list with no "Ungrouped" heading. "Missing tickets" is its own section, because it lists no changes. |
| **The JSON output keeps the bytes of version 1, except for new keys (#68, #57)** | A diff of two saved documents shows only real changes, and the golden files stay valid. The renderer therefore also escapes U+2028 and U+2029. Rejected: an own `serde_json` formatter. |
| **The notes have the Jira site and the page of the filter query (#57)** | `jira_url` is beside `repository_url`, and `run.jira_filter_url` beside `run.jira_filter_jql`, because a template cannot encode a query for a URL. `notes::build` sets both from the origin of `jira.base_url`, as for the ticket links, so no path or password gets into them. The owner approved the change of the golden files: it adds keys and changes no old one. Rejected: only `jira_url` (each template then builds the link itself), a template filter that encodes (a second place for link logic, and useless for `jq`), leaving the keys out when Jira is off (a template fails on an undefined key), and building the URL in `cli` (a second copy of the rule for the site). |
| **Link preprocessors change the finished notes, and routing sees the raw text (#72)** | Every template then has the links with no work. A skipped commit causes no lookup on GitHub. Rejected: a template function for links, which puts link logic into every template. |
| **GitHub links are checked with git alone** | GitHub publishes each pull request as `refs/pull/<N>/head`, and a commit counts when a fetched branch of the remote has it. So no API token is necessary. The preprocessor promises links, so a repository that is not on `github.com` is then an error. Ticket keys are not checked: they come from the user's own regex. |
| **The links are made in a fixed order, with ASCII word boundaries (#78)** | Pull requests, then hashes, then ticket keys, and each pass skips links and URLs. These patterns are ours, and a key inside a text without spaces, such as Chinese, must get its link. Rejected: one regex for all three, because a user's regex can find `123` in `(#123)`. |
| **`generated_at` is in UTC, and small parsers read times (#72, #74)** | The standard library knows neither the local offset nor a date with one. Version 1 wrote local time with its offset. `src/cli/clock.rs` writes the time, and `issue::Timestamp` reads the two forms that Jira tickets need for their order. Rejected: `chrono`, `time` or `jiff` for these few lines. |

### Commands and streams

| Decision | Rationale |
|----------|-----------|
| **`clap` reads the arguments, and wrong ones give exit code 1 (#74)** | `clap` would exit with 2, which means a failed gate here. `init` and `render` win over a ref with the same name, and `shipnotes -- render` reads the branch. Rejected: the `color` feature of `clap`, because the console has its own colours. |
| **`shipnotes render` is its own command, and computes nothing (#36, #80)** | A change of a template then needs no new run of git and Jira, and `jq` or a person can edit the facts first. It has other arguments than a run, so it is not a flag. It loads the config with all gates, so with Jira on it needs the credentials. Rejected: a second, lighter way to load the config, and a config list of outputs (a loop in the shell does it). |
| **`render` refuses an unknown key, and takes a missing key as empty (#68, #80)** | A key that `jq` added must not disappear in silence, and an older document has fewer keys. The structs have a `serde` default, and each enum has the value `Unknown`, which a template sees as `""`. The output itself stays strict: the schema requires every key. Rejected: every key required, and checking that each reference has its target (the template fails there anyway). |
| **`render` accepts documents of 1.x and 2.x (#80)** | 2.0 has the keys of 1.1 with the same meaning, and adds `jira_url` and `run.jira_filter_url`. A document without `$schema`, or with a branch in its URL, is accepted. Look at `READABLE_MAJORS` in `src/render/json/reader.rs` before a new major version. Rejected: any version, because a new one can give a key another meaning. |
| **Every relative path starts at the repository folder** | This is true for `-o`, `--template` and the input of `render`, so `render SHIPNOTES.json` finds what the run wrote, from any folder. `-` is stdin or stdout, and both inputs cannot be stdin. |
| **The current folder decides which repository is read, not `PWD` (#74)** | A program such as `make -C` does not always update `PWD`, so version 1 could read the wrong repository. `--repo-dir` and `SHIPNOTES_REPO_DIR` come first. |
| **The operating system reads the output path as written (#74)** | Removing `..` as text names another file than the shell does when a folder is a link. The message shows the real path, except on Windows, where Rust gives it a `\\?\` prefix that many programs cannot read. |
| **A signal drops the run, and that kills its git processes (#74)** | The signal wins when both are ready: Ctrl-C in a terminal also ends git, and a killed `git patch-id` looks like missing evidence. Rejected: a handler that calls `exit`, which leaves the git processes alone. |
| **A signal that the parent process blocked does not stop the run (#82)** | A process inherits the blocked signals of its parent. Go unblocks SIGINT and `SIGTERM` when it listens for them, so version 1 stopped. tokio does not, so the run goes on to its normal end. This is rare: a normal shell blocks neither signal, and `SIGKILL` still works. The tests start the binary through Perl, which unblocks all signals. Rejected: a call to `pthread_sigmask`, which needs unsafe code, and a new dependency such as `nix`. |
| **A reader that closes stdout early is no error (#74)** | `shipnotes -o - \| head` ends with the normal exit code, so a failed gate still gives 2. A message that cannot go to stderr is dropped, because the notes matter more. |

### Code and checks

| Decision | Rationale |
|----------|-----------|
| **One crate with modules by feature (#59)** | A thin `main.rs`, a `lib.rs`, and a trait only at a real I/O boundary (git, Jira) that needs one. None does so far, because the tests use real repositories and a local server. Rejected: a Cargo workspace, which adds manifests to enforce what one test can. |
| **No role suffixes, no one-type-per-file rule, no README per folder (#59)** | Docs on every module and item carry that information, and lints check that they exist. |
| **A fixed list of dependencies (#59)** | Runtime: `tokio`, `reqwest`, `clap`, `serde`, `serde_json`, `saphyr-parser` (instead of `toml`, #88), `minijinja`, `regex`, `url`, `schemars`, `thiserror`, and `anyhow` only in `main.rs`. Tests: `wiremock`, `tempfile`, `proptest`. Also agreed, and not in use: `indexmap`, `insta`, `assert_cmd`. Any other one needs a row here. Rejected: `dotenvy` (no release since 2023), so the small parser for env files is ours. |
| **Edition 2024, pinned to one stable compiler (#59)** | People, Claude Code and CI get the same compiler and lints, so an update is a deliberate commit. There is no promise for older compilers. |
| **The JSON Schemas are generated from the Rust types (#59)** | A test fails when a committed schema is out of date, so the two cannot drift. The schema of a routing rule is written by hand, because a rule holds built conditions, so tests feed each of its keys to the decoder. Rejected: hand-written schemas. |
| **A small validator in the tests checks the golden files against the schema (#68)** | It fails on a keyword that it does not know, so no rule is skipped in silence. Rejected: the `jsonschema` crate, which adds about 40 crates for one test. It is the next step if the schemas need many more keywords. |
| **`just check` is the one check command, and CI reads its list (#64, #65)** | A green local run means a green CI run, and a new recipe gets its CI job with no second list. The coverage run is the test run. CI never cancels the run of a branch push. Tools and actions are pinned. Rejected: a CI job written out for each recipe. |
| **Mutants run before a push, not in CI (#82)** | They are slow, and a pull request tests all its lines again after each push: about 1,000 mutants for version 2. The git hook `.githooks/pre-push` runs `just mutants` on the lines of the push, on the machine of the developer. A clone without `just install-git-hooks`, or a push with `--no-verify`, skips it, and CI does not notice. Rejected: a CI job for each push, and one that is started by hand. |
| **A line coverage floor that can only go up (#59)** | It started at 92%, the total of version 1. The number is `coverage_floor` in the `justfile`. |
| **Lints by group, plus named `restriction` and `nursery` lints (#64)** | `Cargo.toml` turns on `pedantic` and `cargo`, and names each lint against panics, direct printing, dropped errors and missing docs. Rejected: all of `restriction` (its lints contradict each other) and all of `nursery` (too many false positives). |
| **The layering test reads path tokens, and treats an unlisted module as domain (#64)** | A new or renamed module is checked by default. Rejected: `syn`, a new dependency for one test, and a list of domain modules, which a rename would empty in silence. |
| **The owner approves an edit that can weaken a check (#66)** | Claude Code owns the code and the checks, so a hook stops it from loosening a check in silence. In a permission mode without prompts it denies the edit. For `Cargo.toml` and the `justfile` it compares only the lints and the checks, so a new dependency or recipe stays free. Rejected: guarding the whole of both files (false alarms), and matching shell commands (no simple pattern is reliable), so review the diff for those. |

### Release and work process

| Decision | Rationale |
|----------|-----------|
| **A hand-pushed `v*` tag releases, and the version comes from `Cargo.toml` (#59)** | The owner decides when to release, so a merge can be left to an agent. The release fails when the tag and the version differ. Rejected: the tag as the one source, because Cargo needs a version in the manifest, and a release for each merge that changes the version. |
| **GoReleaser with `cargo-zigbuild` builds the release (#67)** | It builds all six targets on one machine, and it keeps the archive names, `checksums.txt` and the `--release-notes` flow of version 1. The machine must run macOS, because the root certificates need Apple's Security framework. Rejected: `cargo-dist`, and an unofficial copy of Apple's SDK on Linux. |
| **musl for Linux, `gnu` and `gnullvm` for Windows, macOS 13 or later (#67)** | The musl binaries are static, so they run on any distribution. The Windows ones import only DLLs of Windows 10 and later. The config sets the macOS version, or the build machine picks a newer one. The home path of the build machine is not in the binaries. `just snapshot` checks the static Linux binaries and the home path. Rejected: glibc (not static), `msvc` (needs the Windows SDK), and the targets in `rust-toolchain.toml` (every CI job would download them). |
| **crates.io comes last, after the GitHub release (#86)** | A version on crates.io can be yanked but never deleted, and a GitHub release can be deleted. So the workflow checks the tag, runs `just check` and tries `cargo publish --dry-run`, then publishes the archives, then the crate. Each part is a job with only the permissions that it needs, and a failed job can run again alone. Rejected: one job for everything, because GoReleaser would run again after a failed upload of the crate. |
| **Trusted publishing for crates.io, and a token only for the first release (#86)** | crates.io trusts the workflow and gives each run a token for 30 minutes, so no lasting secret is stored. It cannot create a new crate, so the first release uses the secret `CARGO_REGISTRY_TOKEN`, and the owner deletes it after that. Rejected: a token for every release, and a first publish by hand from a laptop, because the checks of the workflow would not protect it. |
| **The release profile makes small binaries and keeps `panic = "unwind"` (#67)** | Full LTO, one codegen unit and `strip` give 7.9 MB instead of 13.2 MB on macOS arm64. Rejected: `panic = "abort"`, because a panic in a task must reach the caller as an error, and `opt-level = "s"`, which trades speed for a size nobody asked for. |
| **shipnotes writes its own release notes** | What ships is what writes the notes, and a bug stops the release before anything is public. The range start is given explicitly, because the tag that was just pushed would win. `.shipnotes.yml` has a group for each commit type in use. Rejected: a pinned older binary, and hiding docs, test and CI commits (most of this history). |
| **Pull requests merge into `master` with a merge commit** | It keeps every commit, and every commit subject is release copy. Rejected: squash (it loses the subjects) and rebase (the ruleset on `master` allows only merge commits). The config skips merge commits. |
| **`/afg` merges its own PRs after a review and green CI (#50)** | Nothing shipped without the owner before. A run opens its PR ready for review only after a `ce-code-review` receipt with no open P0 or P1 finding, waits for CI, and merges with a merge commit. Red or unfinished CI parks the PR. A conflict is resolved by merging `master` into the branch. The files in `autonomous_judges` (`.compound-engineering/config.yaml`) stay with the owner, so a run cannot weaken its own checks: the CI workflows, the lint and dependency settings, the `justfile`, the toolchain and the Claude Code hooks. A new file that decides the result of a check goes into this list and into `guard-checks.sh`. Rejected: rebasing (it needs a force-push), and merging PRs of people or of other skills. |

## 10. Quality requirements

`just check` passes before every commit, and `just --list` shows its recipes. The first lines of the `justfile` name the tools to install.

| Recipe | Fails when |
|--------|------------|
| `fmt` | A file is not formatted. |
| `long-lines` | A line, such as a comment, is over 120 characters. |
| `clippy` | A lint from `Cargo.toml` reports something, in code or in tests. |
| `coverage` | A test fails, or the tests cover too few lines. |
| `doc-test` | An example in the docs fails. |
| `doc` | A link in the docs is broken. |
| `deny` | A dependency has a known vulnerability, or a license or source that `deny.toml` does not allow. |
| `machete` | A dependency is not used. |
| `hooks` | A test of the Claude Code hooks fails. |

`just check-fast` runs only the first three. `just mutants <base>` plants bugs in the lines changed since `<base>`, and fails when the tests do not notice one. It is slow, so it is not part of `just check`. After `just install-git-hooks`, `.githooks/pre-push` runs it before each push of a branch.

CI runs `just check-fast` (the first three) as one job and each other recipe as its own job. It runs no mutants. The job `Rust checks` passes only when all the others pass, so a branch ruleset needs only that name.

**What the tests lock:**

| Contract | Test |
|----------|------|
| The JSON output, byte for byte, and its schema | `tests/json_output.rs` with `testdata/cases/` and `testdata/golden/*.json.golden` |
| The built-in Markdown template | `src/render/markdown/tests.rs` with `testdata/golden/*.golden` |
| The templates of `init` | `src/cli/init/tests.rs` with `testdata/golden/template_*.golden` |
| The committed schemas | `tests/schema.rs`. To write them again, run `UPDATE_SCHEMAS=1 cargo test --test schema`. |
| The binary: exit codes, streams, signals and files | `tests/cli.rs` and `tests/cli/`, on temporary repositories and without the settings of the developer. Each run has a time limit. |
| The config examples in the README | `tests/cli/readme.rs` |

Put the unit tests of a module in a `tests.rs` file beside it. `cargo-llvm-cov` leaves that file out of the coverage, but it counts a test written inside the module as covered code, which makes the total look better than it is.

**Hooks:** Claude Code gets some checks earlier, from `.claude/hooks`, which `.claude/settings.json` turns on:

| Hook | When | What it does |
|------|------|--------------|
| `format-rust.sh` | After an edit | Formats the Rust file, and reports a syntax error. |
| `markdown-fix.sh` | After an edit | Formats the Markdown file, and reports what it cannot fix. |
| `check-before-stop.sh` | Before Claude finishes | Runs `just check-fast` when Rust, Cargo or lint files have uncommitted changes. |
| `guard-checks.sh` | Before an edit | Asks the owner before a change to the lint settings, the Cargo, nextest or toolchain settings, a `justfile` variable, a recipe that `just check` runs, a CI workflow, a hook, the Claude Code settings or an existing golden file. It denies the edit when nobody can answer. |

## 11. Risks and technical debt

- **The output of `git` can change** between versions, and new user settings can change it too. The fixed options in `src/git/command.rs` and `src/git/log.rs` cover those that are known.
- **The Jira API can change.** Only `src/jira/` knows it.
- **A wrong shipped ref finds nothing.** The run only prints which one it used. See `docs/solutions/logic-errors/cherry-picked-work-still-listed-as-new.md`.
- **The Jira templates have their own copy of the commit line** of the built-in Markdown template. A change of the built-in one does not reach them.
- **A shell command can go around `guard-checks.sh`.** Look at the lint settings, the checks and each `#[expect]` in the diff.
- **No lint finds an error dropped with `_ = f()` or `drop(f())`.** Look for both in review.

## 12. Keeping this document in sync

When a change crosses one of these boundaries, update the section in the same commit. Keep the edit small. A wrong statement here is worse than none.

| If you change | Update |
|---------------|--------|
| A module in `src/`: add, remove, rename, or move a responsibility | §5 |
| `OUTER_MODULES` or the paths in `tests/layering.rs` | §5 |
| A file in `src/config` or `src/cli` | The table in §5 |
| The order of the steps in `src/cli/generate.rs` or `src/cli/render.rs`, or a component on a diagram | §6, with its sequence diagram |
| What the program reads or writes, or a layer of the config | §3, §8 |
| The build, the release or the supported systems | §7 |
| A dependency in `Cargo.toml`, or the compiler | §2 for a new constraint, and the row in §9 |
| A recipe of `just check`, a CI job, a hook, or a test that locks a contract | §10 |
| The output, the exit codes or another part of the contract | §1, §10, and a row in §9 |
| A decision that shapes structure, a contract or a trade-off | A row in §9, with the rejected options |
