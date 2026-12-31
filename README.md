<p align="center">
  <img src="website/static/img/banner.svg" alt="shipnotes: git history to release notes, annotated with Jira status" width="100%">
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

`shipnotes` turns your git history into a release-notes file. It reads the commits since your last release and groups them into the sections you define. Then it writes Markdown in a layout you control, or JSON for other tools. When you turn Jira on, each commit also shows its Jira tickets and their status.

## Why `shipnotes`

- **Your commit style, not ours.** Conventional Commits, Jira keys in the subject, or your own naming scheme all work. Your config defines the sections and the rules. The tool has no built-in commit types, groups or ticket statuses.
- **One static binary.** At runtime it needs only the `git` command, plus network access to the Jira REST API when Jira is on.
- **Works with no arguments.** The range starts at your newest release tag, and the GitHub links come from your git remote.
- **Nothing is hidden.** A commit that no rule puts in a section still appears, under "Ungrouped".
- **Finds work that already shipped.** A fix that you cherry-picked to a release branch gets a flag, so it does not read as new work.
- **Works in a monorepo.** `--workdir ./backend` keeps only the commits that change a file in that folder.
- **Change anything for one run.** Every config key is also an environment variable and a `--dotted.key=` flag, which suits CI.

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

## Install

Download a prebuilt binary from the [latest release](https://github.com/alexander-danilenko/shipnotes/releases/latest). There are binaries for Linux, macOS and Windows, on amd64 and arm64. Extract the archive and put `shipnotes` on your `PATH`. To verify the download, use the `checksums.txt` file of the release.

With [Go](https://go.dev/dl/) 1.27 or newer, you can install it instead:

```bash
go install github.com/alexander-danilenko/shipnotes@latest
```

To see the installed version, run `shipnotes --version`.

## Documentation

The full documentation is on the [`shipnotes` website](https://alexander-danilenko.github.io/shipnotes/). Its pages are plain Markdown files in this repository:

- **Start:** [What is `shipnotes`?](website/docs/index.md), [Install](website/docs/install.md), [Quickstart](website/docs/quickstart.md)
- **Understand:** [How `shipnotes` works](website/docs/how-it-works.md), [Terms](website/docs/terms.md)
- **Group commits:** [Config](website/docs/configuration.md), [Range](website/docs/range.md), [Groups and rules](website/docs/routing.md), [Work that already shipped](website/docs/already-shipped.md)
- **Jira:** [Tickets](website/docs/jira.md), [Release plan](website/docs/release-list.md)
- **Output:** [Formats](website/docs/output.md), [Links](website/docs/links.md), [Markdown templates](website/docs/templates.md), [Template examples](website/docs/template-examples.md)
- **CI:** [Change the config for one run](website/docs/overrides.md), [Release gate](website/docs/ci-gate.md), [GitHub Actions](website/docs/github-actions.md)
- **Reference:** [Command line](website/docs/cli.md), [Config keys](website/docs/config-keys.md), [JSON output](website/docs/json-output.md)

## Development

```bash
go test ./...              # run the tests, including the golden-file output tests
go vet ./...               # run the built-in static analysis
golangci-lint run ./...    # run the strict linter (expects 0 issues)
```

The website is a [Docusaurus](https://docusaurus.io/) site in `website/`, and it needs the Node version in [`website/.nvmrc`](website/.nvmrc). To preview it while you edit:

```bash
cd website && nvm use && npm ci && npm start
```

For the design of `shipnotes`, read [`ARCHITECTURE.md`](ARCHITECTURE.md). For the project rules, read [`CLAUDE.md`](CLAUDE.md).

`shipnotes` writes its own release notes: from 1.0.0 on, every [GitHub Release](https://github.com/alexander-danilenko/shipnotes/releases) body is generated by `shipnotes` from this repository's history, configured by [`.shipnotes.yml`](.shipnotes.yml).

The Go gopher was designed by [Renee French](https://reneefrench.blogspot.com/) and is licensed under [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/). The banner uses the head from the [vector](https://github.com/golang-samples/gopher-vector) by Takuya Ueda ([CC BY 3.0](https://creativecommons.org/licenses/by/3.0/)), with a cap and a pipe added.
