# `application` — the use case

The application layer. It runs the one use case, "generate release notes", by calling the domain's ports: validate the range, read the commits, optionally search Jira for the filter tickets, build the model, render it and write the file. It knows no concrete adapter; the cli wires them in. Start reading the codebase here, at `generate_notes.service.go`.

## File map

Files are named `<subject>.<role>.go` and grouped by role (see "File naming" in the root `CLAUDE.md`).

```text
Services
  generate_notes.service.go       Service: runs the use case end to end (New, Run).
Ports
  issue_searcher.port.go          Port: turns a JQL query into issue keys (Jira only).
  writer.port.go                  Port: writes the rendered notes and returns the final path.
DTOs
  input.dto.go                    What the caller passes in: range start, output path, JQL.
  result.dto.go                   What the run reports back: commit count, output path and the model, gate failures included.
Tests
  generate_notes.service_test.go  Run against fake ports.
```
