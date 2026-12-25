# shipnotes: project rules

shipnotes generates release notes from git history, as Markdown or JSON. Routing rules in the config sort commits into groups. With Jira enabled, each commit is linked to its tickets.

shipnotes is written in Rust. [`ARCHITECTURE.md`](ARCHITECTURE.md) describes the modules and the layering (§5), the checks and the Claude Code hooks (§10), and every decision with its reasons (§9). [`CONCEPTS.md`](CONCEPTS.md) defines the domain words. `docs/solutions/` holds lessons from past problems: search it before you work in an area.

## Product rules

- **The code has no opinion about workflow.** Commit types, groups and "done" statuses exist only in the config. Every default is in the one embedded default config, never in code.
- **Nothing disappears in silence.** A commit that no rule groups appears under "Ungrouped". A commit that a rule skips is listed in the JSON output. A commit with a gate failure is never skipped.
- **The contract is stable:** config key names and nesting, CLI flags, `SHIPNOTES_*` variables, JSON output and exit codes (`0` success, `1` error, `2` gate failed with the notes written).
- **The notes go to the output, messages go to stderr.** With `-o -`, stdout holds only the notes.

### The JSON output has everything

A Markdown template reads the `--format=json` document and nothing else. A template must be able to iterate over anything and reference anything without computing it.

- Every map has an `*_order` list beside it. Every cross-reference is a key of a top-level map.
- Every link is a complete URL on the object it belongs to.
- Renderers compute nothing. If a template needs a new value, add it to the `notes` model, its schema and the golden files.

### Templates

Write every shipped or documented `minijinja` template for a reader who has never used the language.

- Name every variable in full. A collection is plural and its item is singular: `{% for commit_hash in commits_order %}`, never `c` or `item`.
- Give a looked-up object its own name with `{% set commit = commits[commit_hash] %}`. Do not nest lookups in an output line.
- Put each tag on its own line and trim with `{%-` and `-%}`, so that the template shows the blank lines of the output. Put repeated lines in one macro.
- Use only what `minijinja` has built in. A new filter or function needs a decision row in §9.

## Rust code

`just check` is the judge, and it passes before every commit. The rules below are those it cannot check.

- **Structure:** modules by feature, with small interfaces. The root file of a module sits beside its folder (`git.rs` and `git/`), never `mod.rs`. No role suffixes in names, no README per folder. A trait only at a real I/O boundary (git, Jira).
- **Errors:** one `thiserror` enum per module, and `anyhow` only in `main.rs`. Write messages as prose that tells the user what to do. A config problem names the key and its source.
- **Dropped errors:** no lint finds `_ = f()` or `drop(f())` on a `Result`. Look for both in review.
- **Docs:** say what an item is for or why it is so, not what the code does.
- **Tests:** the name states the behavior. Put unit tests in a `tests.rs` file beside the module. Prove a bug fix with a test that failed first.
- **Dependencies:** only those in the "fixed list of dependencies" row of §9. Another one needs its own row first.
- **Checks:** never weaken a check to make it pass. If a check is wrong, tell the owner.

### Golden files

`testdata/cases/` holds the inputs and `testdata/golden/` the exact output. An existing golden file is the output contract: change the code, not the file. A new golden file is free. If the owner approves a change of the output, the commit message says why it changed.

### RustRover

RustRover has an MCP server. Pass the main checkout as the project path.

- Navigate with `search_symbol`, `analyze_calls` and `get_symbol_info`. Search for an existing helper before you write one, and find the callers before you change a function.
- Rename with `rename_refactoring`, with a preview first. Then read the diff.
- Lint the files you edited with `lint_files`.

It does not index other worktrees: a result for a file there proves nothing, and a rename changes the main checkout. There, or when the IDE does not run, use `rg` and the compiler.

## Keep ARCHITECTURE.md in sync

A change that crosses an architectural boundary updates `ARCHITECTURE.md` in the same commit. [§12](ARCHITECTURE.md#12-keeping-this-document-in-sync) maps each kind of change to its section.

- Record each decision that shapes structure, a contract or a trade-off as a row in §9, with the rejected options. A ticket comment or a plan is not the record.
- Every diagram there is Mermaid.

## Documentation style

- Write simple English, and one line per paragraph: do not wrap prose by hand.
- Describe the project as it is now, in documents and in comments. Never mention or compare with an earlier major version: a reader or an agent can take its state for the current one, and the history is in git. A comparison with an earlier minor version of the same major is fine, such as "since 2.1". A "Rejected" note in §9 names an option and why it is worse, not a past state.
- After an edit, `npx markdownlint-cli2` reports zero errors.
- `docs/plans/` and `docs/brainstorms/` are gitignored scratch. No tracked file refers to them. A lasting result goes into `docs/solutions/` (with `/ce-compound`), `ARCHITECTURE.md`, `CONCEPTS.md`, a test or a lint.

## Git

- **Commit messages** are `type(scope): description`. Every subject is release copy: it appears in the release notes.
- **Run `just install-git-hooks` once in a clone.** Each `git push` then tests the changed lines with mutants. An agent never pushes with `--no-verify`.
- **Stage files by name.** Never use `git add -A` or `git add .`.
- **No AI or tool attribution** in commits, PRs or issues.
- **Until the release of 2.0.0, work is committed directly to `v2-rust`,** with no PR per ticket. Agents commit there without asking after `just check` passed once. They do not push: the owner decides when. Never force-push.
- **`master` changes only through a PR with a merge commit.** For 2.0.0, the owner merges one PR from `v2-rust`. Agents never merge into `master`. The one exception is a `/afg` run, which merges its own PRs under the rules of its row in §9.

## Releases

A pushed `v*` tag is a release. The owner alone pushes tags. Agents never create a tag and never publish the crate.

- The version is in `Cargo.toml`, and the release fails when the tag is different.
- The next version follows the commits since the last tag: a breaking change (`!`) is major, a `feat` is minor, anything else is a patch.
- shipnotes writes the release body itself with the committed config. A commit under "Ungrouped" there means that the config needs a rule for its type.

The steps for the owner:

1. Run `just snapshot` on macOS. It checks the binaries in ways that the workflow does not.
2. Set `version` in `Cargo.toml` and run `cargo check`, which updates `Cargo.lock`. Commit both as `build: release 2.0.0`, and bring the commit to `master` through a PR.
3. Tag the merge commit and push only the tag: `git tag v2.0.0 && git push origin v2.0.0`. The workflow does the rest.
4. If a job fails, use "Re-run failed jobs". If the job for GitHub failed after it created the release, first run `gh release delete v2.0.0`, which keeps the tag. If the workflow says that the tag is not the version in `Cargo.toml`, nothing was published: delete the tag and push a correct one. If the crate came from the wrong commit, release the next patch version, because crates.io never accepts the same version twice.
5. After the release, set `version` to the next one with `-dev`, such as `2.1.0-dev`, and run `cargo check`. Commit both files as `build: start 2.1.0-dev`, and bring the commit to `master` through a PR. Without this step, development builds call themselves 2.0.0 and link to its schemas.

Nothing goes to crates.io yet: the job `crate` in `release.yml` is commented out. When the owner turns it on, the first release there needs a token, because trusted publishing cannot create a crate:

1. Before the tag, create a token on crates.io with the scope `publish-new`, only for the crate `shipnotes`, that expires soon. Run `gh secret set CARGO_REGISTRY_TOKEN` and paste it.
2. After the release, open the settings of the crate on crates.io and add a trusted publisher: this repository, with the workflow `release.yml`.
3. Run `gh secret delete CARGO_REGISTRY_TOKEN`, and revoke the token on crates.io.

## Tickets

Work is tracked as GitHub issues on the project board linked to this repository. Find its number with `gh repo view --json projectsV2 -q '.projectsV2.Nodes[] | "\(.number) \(.title)"'`.

- Record progress, trade-offs and decisions as comments on the ticket while you work.
- Follow the links of a ticket. Never start one while a blocker has a status other than `In review` or `Done`.
- After a `Done` ticket is released, archive its item: `gh project item-archive <number> --owner <owner> --id <item-id>`.

| Status | Meaning |
|--------|---------|
| `Backlog` | An idea or a short plan. |
| `Ready to start` | A detailed plan with every decision made. |
| `In progress` | Implementation has started. Move the ticket here when you start. |
| `In review` | It waits for a human review or, for a commit on `v2-rust`, for the push. Do not watch the PR or its CI. |
| `Done` | The work landed: on `v2-rust` until the release of 2.0.0, and on `master` after it, with green CI and a clean code review. |
