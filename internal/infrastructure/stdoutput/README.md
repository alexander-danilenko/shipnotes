# `stdoutput` — the notes on standard output

The Writer adapter (application.Writer) for `-o -`: writes the rendered notes to standard output unchanged, so they can be piped into another program, and reports `stdout` as where they went. The cli picks it instead of `fileoutput` when the output is `-`.

## File map

Files are named `<subject>.<role>.go` and grouped by role (see "File naming" in the root `CLAUDE.md`).

```text
Adapters
  writer.adapter.go       Writer: copies the notes to an io.Writer, reports "stdout".
Tests
  writer.adapter_test.go  Bytes unchanged, the reported location, a failing writer.
```
