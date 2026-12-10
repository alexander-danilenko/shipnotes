# `git` — the git adapter

Runs the `git` command. The Repository adapter (commit.Repository) validates the range start, reads the range's commits and records the evidence of already-shipped work from cherry-pick trailers and patch ids. The GithubIndex adapter (notes.GithubIndex) tells which pull requests and commits exist on GitHub. `remote.go` infers the GitHub base URL, default branch and newest reachable tag, and resolves a ref to its commit.

## File map

Files are named `<subject>.<role>.go` and grouped by role (see "File naming" in the root `CLAUDE.md`).

```text
Adapters
  github_index.adapter.go                GithubIndex: existing pull requests and commits on GitHub.
  repository.adapter.go                  Repository: Validate and Log, with already-shipped evidence.
Helpers
  parser.go                              Parses raw `git log` output into commits.
  remote.go                              GitHub base URL, matching remote, default branch, newest tag, ResolveCommit.
Tests
  github_index.adapter_internal_test.go  GithubIndex against a real remote.
  parser_internal_test.go                Log parsing.
  remote_internal_test.go                Remote URL parsing and matching, and ref resolution.
  repository.adapter_internal_test.go    Repository against real git repositories.
```
