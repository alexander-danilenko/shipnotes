// Package markdown renders the shipnotes model to Markdown with a minijinja
// template. It is the adapter that implements the domain's notes.Renderer port.
// The template reads exactly the document --format=json writes, decoded into
// plain maps and lists, so a user's template can use the keys that
// schema/shipnotes-output.schema.json documents, by the same names.
//
// The built-in template is not here: it is the default value of
// markdown.template in templates/default.config_template.yml, so the renderer
// always receives a template from the config. Config validation also calls
// ParseTemplate, so a broken template is reported with its line.
package markdown

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/mitsuhiko/minijinja/minijinja-go/v3"

	"github.com/alexander-danilenko/shipnotes/internal/domain/notes"
)

// Renderer turns the shipnotes model into Markdown. It satisfies
// notes.Renderer.
type Renderer struct {
	template *minijinja.Template
	// json writes the model as the --format=json document the template reads.
	json notes.Renderer
}

// New returns a Renderer for templateText, the config's markdown.template
// (whose default, the built-in template, is in the default config).
// jsonRenderer must write the --format=json document.
func New(templateText string, jsonRenderer notes.Renderer) (*Renderer, error) {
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

	return r.template.Render(data)
}
