# `jsonoutput` — JSON output

The JSON Renderer adapter (notes.Renderer): writes the model as indented JSON with `$schema` first. The Markdown renderer reads this same document.

## File map

Files are named `<subject>.<role>.go` and grouped by role (see "File naming" in the root `CLAUDE.md`).

```text
Adapters
  renderer.adapter.go       Renderer: model -> JSON.
DTOs
  document.dto.go           The written JSON: $schema, then the model.
Tests
  renderer.adapter_test.go  Output matches the JSON golden files.
  schema_sync_test.go       Model keys match schema/shipnotes-output.schema.json.
```
