# `application` — the use case

The application layer. It runs the two use cases by calling ports. "Generate release notes" validates the range, reads the commits, optionally searches Jira for the filter tickets, builds the model, renders it and writes it. "Render saved notes" (`shipnotes render`) reads a document that `--format=json` wrote, renders it and writes it, with no git or Jira. It knows no concrete adapter; the cli wires them in, and resolves the output path before either use case sees it. Start reading the codebase here, at `generate_notes.service.go`.

## File map

Files are named `<subject>.<role>.go` and grouped by role (see "File naming" in the root `CLAUDE.md`).

```text
Services
  generate_notes.service.go       Service: runs the use case end to end (New, Run).
  render_notes.service.go         RenderService: reads a saved JSON document, renders it, writes it.
Ports
  issue_searcher.port.go          Port: turns a JQL query into issue keys (Jira only).
  notes_reader.port.go            Port: reads back a document --format=json wrote, from a file or stdin.
  writer.port.go                  Port: writes the rendered notes and returns where they went.
DTOs
  input.dto.go                    What the caller passes in: range start, output path, JQL.
  result.dto.go                   What the run reports back: commit count, output path and the model, gate failures included.
Tests
  generate_notes.service_test.go  Run against fake ports.
  render_notes.service_test.go    RenderService against fake ports: the flow, and errors naming the input.
```
