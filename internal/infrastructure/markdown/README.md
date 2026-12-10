# `markdown` — Markdown output

The Markdown Renderer adapter (notes.Renderer): runs `markdown.template` over the JSON output. The built-in template is not here: it is the default value of `markdown.template` in `templates/default.config_template.yml`, so the renderer always receives a template from the config. ParseTemplate is also used by config validation, so a broken template is reported with its line.

## File map

Files are named `<subject>.<role>.go` and grouped by role (see "File naming" in the root `CLAUDE.md`).

```text
Adapters
  renderer.adapter.go       Renderer: template over the JSON output -> Markdown.
Errors
  template.errors.go        TemplateError: a template that does not parse, with its line.
Helpers
  parse.go                  ParseTemplate, and the one extra template function, join.
Tests
  parse_test.go             Template errors and join.
  renderer.adapter_test.go  The built-in template's output matches the Markdown golden files.
```
