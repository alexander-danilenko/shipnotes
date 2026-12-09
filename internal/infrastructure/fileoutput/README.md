# `fileoutput` — the output file

The Writer adapter (application.Writer): writes the rendered notes to disk, creating parent folders and keeping a symlinked target a link, and returns the absolute path.

## File map

Files are named `<subject>.<role>.go` and grouped by role (see "File naming" in the root `CLAUDE.md`).

```text
Adapters
  writer.adapter.go       Writer: writes the output file, returns its path.
Tests
  writer.adapter_test.go  Paths, parents, symlinks and failures.
```
