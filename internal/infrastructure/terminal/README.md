# `terminal` — console output

The Console adapter (report.Reporter): colored progress output with a small ANSI helper, and a status line that the next message replaces when the output is a terminal.

## File map

Files are named `<subject>.<role>.go` and grouped by role (see "File naming" in the root `CLAUDE.md`).

```text
Adapters
  console.adapter.go                Console: header, status, success, failure, warning, dim.
Tests
  console.adapter_internal_test.go  Status line replacement and redirected output.
```
