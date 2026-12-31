// Package jsonoutput renders the shipnotes model as JSON and reads that JSON
// back. Renderer is an adapter for the domain's notes.Renderer port; the
// Markdown renderer reads the document it writes. Reader is the adapter for the
// application's NotesReader port, which `shipnotes render` uses. It is strict:
// an unknown key is an error, and so is a $schema pinned to another major
// version. schema/shipnotes-output.schema.json describes the shape.
package jsonoutput

import (
	"encoding/json"
	"strings"

	"github.com/alexander-danilenko/shipnotes/internal/domain/notes"
)

// Renderer turns the shipnotes model into indented JSON. It satisfies
// notes.Renderer.
type Renderer struct {
	schemaURL string
}

// New returns a JSON Renderer whose output names schemaURL in its "$schema"
// key, so editors and tools can validate and autocomplete it.
func New(schemaURL string) *Renderer {
	return &Renderer{schemaURL: schemaURL}
}

// Render writes the model as JSON, after its "$schema" key, indented by two spaces, ending in a newline.
// Keys follow the model's struct field order, and map keys are sorted, so the
// same model always gives the same bytes. Characters such as <, > and & are
// kept as they are: the output is a file to read, not HTML to embed.
func (r *Renderer) Render(model notes.ReleaseNotes) (string, error) {
	var out strings.Builder

	encoder := json.NewEncoder(&out)
	encoder.SetEscapeHTML(false)
	encoder.SetIndent("", "  ")

	if err := encoder.Encode(document{Schema: r.schemaURL, ReleaseNotes: model}); err != nil {
		return "", err
	}

	return out.String(), nil
}

// document is the written JSON: "$schema" first, then the model's own keys.
// The embedded struct's fields are flattened into the same object. JSON keys
// follow field order, so the embedded field must come second.
type document struct {
	Schema             string `json:"$schema"`
	notes.ReleaseNotes        //nolint:embeddedstructfieldcheck // "$schema" must be the first key.
}
