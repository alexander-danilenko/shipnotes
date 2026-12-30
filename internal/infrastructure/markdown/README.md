# `markdown` — Markdown output

The Markdown Renderer adapter (notes.Renderer): runs `markdown.template`, a [minijinja](https://docs.rs/minijinja/latest/minijinja/syntax/) template, over the JSON output. The built-in template is not here: it is the default value of `markdown.template` in `templates/default.config_template.yml`, so the renderer always receives a template from the config. ParseTemplate is also used by config validation, so a broken template is reported with its line.

## File map

Files are named `<subject>.<role>.go` and grouped by role (see "File naming" in the root `CLAUDE.md`).

```text
Adapters
  renderer.adapter.go       Renderer: template over the JSON output -> Markdown.
Errors
  template.errors.go        TemplateError: a template that does not parse, with its line.
Helpers
  parse.go                  ParseTemplate: the minijinja settings, and the line of a parse error.
Tests
  parse_test.go             A template that does not parse is reported with its line.
  renderer.adapter_test.go  The built-in template matches the golden files; user templates and their errors.
```
