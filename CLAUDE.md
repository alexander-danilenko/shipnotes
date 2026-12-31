# shipnotes

`shipnotes` is a Go CLI that generates release notes from git history, as Markdown or JSON. Rules in `.shipnotes.yml` put commits into groups, and Jira is optional. It ships as one static binary that needs only the `git` command at run time.

## You own this code

You are the owner and long-term maintainer of this codebase, not only a contributor. The author decides what the product does. You are responsible for the result: code that works, is tested, and is easy to change next month.

- **Fix what you touch.** While you work on a task, also fix tech debt, dead code, duplication and bad structure in the code around it, without asking. This includes a small problem that you only notice there, such as a missing test case: fix it instead of reporting it. Finish the task first.
- **Record what is bigger.** When a refactor reaches beyond the code around the task, create a GitHub issue for it and tell the author. A `/afg` run may build and merge that issue.
- **Keep cleanup separate.** It goes in its own commits, and your summary names every cleanup you made.

In this repository these rules replace two others that can be active in your session: "Report P2 and P3, do not fix them" in the author's global `CLAUDE.md`, and the preference of ponytail for the shortest diff and the existing structure.

Ownership has limits:

- **Ask before a commit or a push.** A `/afg` run counts as asking, within its saved settings in `.compound-engineering/config.yaml`.
- **Ask before you change a public contract:** the CLI, the config keys, or the JSON or Markdown output. A task or an issue in which the author asks for the change is the approval. An issue that you wrote yourself is not.
- **Never create or push a `v*` tag**, because it publishes a release. Never force-push, and never delete `master` or remove a commit from it.

## Where the facts are

- `ARCHITECTURE.md`: the layers, ports, run flow and every design decision. Read it before you change the structure.
- `internal/**/README.md`: what each package is for, and a map of its files.
- `templates/default.config_template.yml`: every config key with its default. It is embedded in the binary and is the only place that holds a default.
- `website/docs/`: how the tool behaves for a user. `CONCEPTS.md`: the vocabulary of the project.
- `docs/solutions/`: solved problems, by category. Read the ones for the area you work in.

Start reading the code at `internal/application/generate_notes.service.go`, which runs the whole flow.

## Checks

A task is done when all of these pass:

```bash
go build ./... && go vet ./... && go test ./...
golangci-lint run ./...   # must report 0 issues
npx markdownlint-cli2     # must report 0 issues; add --fix to format
(cd website && npm audit) # after a change to its packages: must report 0 vulnerabilities
```

Fix a linter finding instead of silencing it. A `//nolint` needs a `// reason`.

The golden files in `testdata/golden/` lock the exact output. After an intentional change to a template or to the `notes` model, update them, then review the diff, because that diff is the record of what changed for users:

```bash
go test ./internal/infrastructure/markdown ./internal/infrastructure/jsonoutput ./internal/cli -update
```

## Change these together

### Keep ARCHITECTURE.md in sync

A change to a package, a port, the run flow, the build, a dependency or the output contract updates `ARCHITECTURE.md` in the same change. Its section 12 says which section. A decision that shapes the structure, a contract or a trade-off gets a row in section 9, with the options you rejected, also when it was made in a ticket or a conversation. Diagrams there are Mermaid.

### JSON schemas

| Schema | Its Go side |
|---|---|
| `schema/shipnotes.schema.json` | `internal/infrastructure/config/*.dto.go`, and the defaults in `templates/default.config_template.yml` |
| `schema/shipnotes-output.schema.json` | `internal/domain/notes/*.dto.go`, and the JSON golden files |

Tests compare the keys, the required lists, the defaults and the routing conditions. No test compares types, allowed values or descriptions, so check those yourself.

### User documentation

A change that a user can see updates its page in the same change. Most pages have no test, so search for the old name: `rg '<old name>' website/docs website/src README.md`.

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

Read [`website/CLAUDE.md`](./website/CLAUDE.md) before you change anything under `website/`.

### Package READMEs

Every package and layer under `internal/` has a `README.md` with a short purpose paragraph and a File map. `readme_sync_test.go` checks the structure. The descriptions are yours to keep true.

## Design rules

- **The Go code has no opinion about workflow.** Commit types, groups and "done" statuses live only in the config. A commit that no rule groups still appears, under "Ungrouped", so nothing is hidden without a trace.
- **The JSON output holds everything a template could need**, because a Markdown template reads only that document and renderers compute nothing. Every map has an `*_order` list beside it, every cross-reference is a key of a top-level map, and every link is a complete URL on its own object. Add a derived value to the `notes` model, its schema and the golden files, never to a renderer.
- **Use the standard library.** The only two dependencies are `gopkg.in/yaml.v3` and `minijinja-go/v3`. A new one needs a reason that is worth a row in `ARCHITECTURE.md` section 9.

## Code

Write idiomatic Go for an experienced Go developer. New doc comments follow the Go convention, and comments explain why. Leave an existing comment alone until you change the code that it describes.

### File naming

The layout below stays in force until the issue about it is built ([#98](https://github.com/alexander-danilenko/shipnotes/issues/98)), so that the repository is never half converted.

A file is named `<subject>.<role>.go` in snake_case, and holds one named struct, interface or enum type with its constructor, methods and private helpers. The roles:

| Suffix | Holds |
|---|---|
| `.entity.go` | a domain type with rules (methods) |
| `.dto.go` | a data carrier: fields only, plus (un)marshal hooks or `String` |
| `.enum.go` | a named type whose values are constants |
| `.port.go` | an interface (port), without an `I` prefix |
| `.service.go` | domain or use-case logic |
| `.condition.go` | one routing condition |
| `.adapter.go` | an infrastructure type that implements a port |
| `.errors.go` | an error type |
| `.mapper.go` | conversion between the shapes of two layers |
| `.controller.go` | the driving adapter (the cli entry) |
| `.module.go` | the composition root |

- A file with only helper functions has a plain name (`regex.go`), and so does a companion file with private methods of one service (`release_notes_assembly.go`). A package comment on its own goes in `doc.go`.
- A small private type that only one file uses stays in that file.
- A test is named after its file: `<subject>.<role>_test.go`, or `<subject>_<theme>.<role>_test.go`.

## Writing templates

People who have never used a template language read the [minijinja](https://docs.rs/minijinja/latest/minijinja/syntax/) templates that this project ships or documents. For all of them:

- Name every variable in full. A collection is plural and an item is its singular: `for commit_hash in commits_order`, `for ticket_key in missing_tickets`. Never `t`, `c`, `i`, `item` or `this`.
- Give a looked-up object its own variable (`{%- set commit = commits[commit_hash] %}`) instead of a lookup inside an output line.
- Put each block tag on its own line and trim with `{%-` and `-%}`, so the blank lines of the output are visible in the template. A line used in several places is one `macro`.
- Use only the filters, tests and functions that minijinja has.

## Markdown

Write each paragraph as one line, without hard wraps, so an edit changes one line in the diff. Never reflow the byte-locked text: `testdata/golden/*.golden` and the `markdown.template` text in `templates/*.config_template.yml`.

Plans and brainstorms in `docs/` are gitignored scratch. A lasting result goes into `docs/solutions/` (through `/ce-compound`), `ARCHITECTURE.md`, `CONCEPTS.md`, a test or a lint rule. A solution doc never refers to a plan, because the next reader will not have it.

## Git and releases

- Write commit messages as `type(scope): description` (Conventional Commits). Each subject on `master` is release copy, because `shipnotes` writes its own release notes from them. A new type needs a group and a rule in `.shipnotes.yml`, or its commits land under "Ungrouped".
- Stage files by name, never with `git add -A` or `git add .`.
- Do not credit an AI or a tool in commits, PRs or issues.
- `master` is the only long-lived branch. Work can go straight to it, and a PR is optional. CI runs only after a push, so run the checks first.
- A PR is a draft (`gh pr create --draft --base master`) that the author merges with a merge commit. A `/afg` run is the exception: it opens its PR ready for review and only after a `ce-code-review` receipt with no open P0 or P1 finding, linked in the PR body. It merges only its own PRs, after `ci.yml` passes in that run. Red or unfinished CI parks the PR. It resolves a conflict by merging `master` into the branch, and parks the PR when the checks then fail or the conflict touches a judged file.
- Any other agent pushes or merges to `master` only when the author asks.
- The author releases by pushing a `v*` tag on `master`, which also publishes the website. The tag is the only place that holds the version. When asked for the next version: a breaking change (`!`) is major, a `feat` is minor, anything else is a patch. A `v2` tag also needs `/v2` at the end of the module path in `go.mod`.

## Tickets

Work is tracked as GitHub issues on the project board of this repository. Find the board with `gh repo view --json projectsV2`.

- Record progress, trade-offs and decisions as comments on the ticket while you work.
- Follow the parent, the references and the blockers of a ticket. Do not start a ticket while a blocker has a status other than `In review` or `Done`.
- `Closes #N` in a PR body or in a commit that reaches `master` closes the ticket.

| Status | Meaning |
|---|---|
| `Backlog` | An idea, or a short high-level plan |
| `Ready to start` | A detailed plan with every trade-off decided |
| `In progress` | Someone changes the code. Move the ticket here when you start |
| `In review` | Waits for a person. Do not watch the PR, its CI or its reviews. A `/afg` run's own wait for `ci.yml` is not watching |
| `Done` | The work is on `master`. After a `v*` tag contains it, archive the item: `gh project item-archive <number> --owner <owner> --id <item-id>` |
