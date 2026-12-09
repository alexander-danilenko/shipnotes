# `commit` — commits

The Commit entity: one git commit, reduced to what the release notes need, with the rules for reading git's cherry-pick and revert trailers. Its port, Repository, is how the use case reads the range's commits.

## File map

Files are named `<subject>.<role>.go` and grouped by role (see "File naming" in the root `CLAUDE.md`).

```text
Entities
  commit.entity.go       Commit, plus ExtractCherryPickSources and ExtractRevertedCommits.
Ports
  repository.port.go     Port: validate the range start and read its commits (Validate, Log).
Tests
  commit.entity_test.go  Trailer extraction.
```
