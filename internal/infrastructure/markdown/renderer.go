// Package markdown renders the shipnotes model to Markdown with a Go
// text/template. It is the adapter that implements the domain's notes.Renderer
// port. The template reads exactly the document --format=json writes, decoded
// into plain maps and lists, so a user's template can use every key that
// schema/shipnotes-output.schema.json documents, by the same names.
package markdown

import (
	_ "embed"
	"encoding/json"
	"fmt"
	"strings"
	"text/template"

	"github.com/alexander-danilenko/shipnotes/internal/domain/notes"
)

// defaultTemplate is the built-in template, used when the config sets no
// markdown.template. It is compiled into the binary at build time.
//
//go:embed templates/shipnotes.tmpl
var defaultTemplate string

// DefaultTemplate returns the built-in template's text.
func DefaultTemplate() string {
	return defaultTemplate
}

// Renderer turns the shipnotes model into Markdown. It satisfies
// notes.Renderer.
type Renderer struct {
	template *template.Template
	// json writes the model as the --format=json document the template reads.
	json notes.Renderer
}

// New returns a Renderer for templateText, or for the built-in template when
// templateText is empty. jsonRenderer must write the --format=json document.
func New(templateText string, jsonRenderer notes.Renderer) (*Renderer, error) {
	if templateText == "" {
		templateText = defaultTemplate
	}

	parsed, err := ParseTemplate(templateText)
	if err != nil {
		return nil, fmt.Errorf("markdown.template: %w", err)
	}

	return &Renderer{template: parsed, json: jsonRenderer}, nil
}

// Render writes the model as JSON, reads that JSON back as plain data, and runs
// the template on it. Going through the JSON text is what guarantees the
// template sees the same keys and values as --format=json.
func (r *Renderer) Render(model notes.ReleaseNotes) (string, error) {
	document, err := r.json.Render(model)
	if err != nil {
		return "", err
	}

	// UseNumber keeps a number such as a pull-request number printing as
	// written ("7"), not as a float.
	decoder := json.NewDecoder(strings.NewReader(document))
	decoder.UseNumber()

	var data map[string]any
	if err := decoder.Decode(&data); err != nil {
		return "", fmt.Errorf("read the JSON output back: %w", err)
	}

	var out strings.Builder
	if err := r.template.Execute(&out, data); err != nil {
		return "", err
	}

	return out.String(), nil
}
