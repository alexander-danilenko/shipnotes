# `jsonoutput` — JSON output

JSON in both directions. The Renderer adapter (notes.Renderer) writes the model as indented JSON with `$schema` first; the Markdown renderer reads this same document. The Reader adapter (application.NotesReader) reads such a document back for `shipnotes render`, from a file or stdin: strictly, so an unknown key is an error, and refusing a `$schema` pinned to another major version.

## File map

Files are named `<subject>.<role>.go` and grouped by role (see "File naming" in the root `CLAUDE.md`).

```text
Adapters
  reader.adapter.go         Reader: JSON file or stdin -> model, strict, with the $schema major check.
  renderer.adapter.go       Renderer: model -> JSON.
DTOs
  document.dto.go           The written JSON: $schema, then the model.
Tests
  reader.adapter_test.go    Every JSON golden renders back to its Markdown golden; strictness, versions, stdin.
  renderer.adapter_test.go  Output matches the JSON golden files.
  schema_sync_test.go       Model keys match schema/shipnotes-output.schema.json.
```
