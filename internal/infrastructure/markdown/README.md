# `markdown` — Markdown output

The Markdown Renderer adapter (notes.Renderer): runs `markdown.template` (or the built-in template) over the JSON output. ParseTemplate is also used by config validation, so a broken template is reported with its line.

## File map

Files are named `<subject>.<role>.go` and grouped by role (see "File naming" in the root `CLAUDE.md`).

```text
Adapters
  renderer.adapter.go       Renderer: template over the JSON output -> Markdown.
Errors
  template.errors.go        TemplateError: a template that does not parse, with its line.
Helpers
  parse.go                  ParseTemplate, and the one extra template function, join.
Folders
  templates/                shipnotes.tmpl, the built-in template.
Tests
  parse_test.go             Template errors and join.
  renderer.adapter_test.go  Output matches the Markdown golden files.
```
