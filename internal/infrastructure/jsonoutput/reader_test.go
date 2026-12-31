package jsonoutput_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/alexander-danilenko/shipnotes/internal/infrastructure/jsonoutput"
	"github.com/alexander-danilenko/shipnotes/internal/infrastructure/markdown"
	"github.com/alexander-danilenko/shipnotes/templates"
)

// builtInTemplate reads the built-in template, markdown.template in the
// default config.
func builtInTemplate(t *testing.T) string {
	t.Helper()

	text, ok := templates.Get(templates.DefaultName)
	if !ok {
		t.Fatal("no default config")
	}

	var defaults struct {
		Markdown struct {
			Template string `yaml:"template"`
		} `yaml:"markdown"`
	}
	if err := yaml.Unmarshal([]byte(text), &defaults); err != nil {
		t.Fatalf("read the default config: %v", err)
	}

	return defaults.Markdown.Template
}

// TestReadRendersEveryGoldenBack is the round-trip contract of `shipnotes
// render`: every JSON golden, read back strictly and rendered with the built-in
// template, gives exactly the Markdown golden of the same case.
func TestReadRendersEveryGoldenBack(t *testing.T) {
	paths, err := filepath.Glob(filepath.Join("..", "..", "..", "testdata", "golden", "*.json.golden"))
	if err != nil || len(paths) == 0 {
		t.Fatalf("list JSON goldens: %v (%d found)", err, len(paths))
	}

	renderer, err := markdown.New(builtInTemplate(t), jsonoutput.New(testSchemaURL))
	if err != nil {
		t.Fatalf("built-in template: %v", err)
	}

	for _, path := range paths {
		name := strings.TrimSuffix(filepath.Base(path), ".json.golden")

		t.Run(name, func(t *testing.T) {
			model, err := jsonoutput.NewReader(nil, "1").Read(path)
			if err != nil {
				t.Fatalf("read: %v", err)
			}

			got, err := renderer.Render(model)
			if err != nil {
				t.Fatalf("render: %v", err)
			}

			want, err := os.ReadFile(strings.TrimSuffix(path, ".json.golden") + ".golden")
			if err != nil {
				t.Fatalf("read Markdown golden: %v", err)
			}

			if got != string(want) {
				t.Errorf("render of %s differs from %s.golden:\n%s", path, name, got)
			}
		})
	}
}

// writeDocument writes a JSON document to a temporary file and returns its path.
func writeDocument(t *testing.T, content string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "notes.json")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write document: %v", err)
	}

	return path
}

func TestReadAcceptsSchemaVersions(t *testing.T) {
	for name, document := range map[string]string{
		"no $schema":      `{"generated_at": "2026-12-08T10:30:00Z"}`,
		"same major":      `{"$schema": "https://x/shipnotes/v1.4.2/schema/s.json"}`,
		"unpinned master": `{"$schema": "https://x/shipnotes/master/schema/s.json"}`,
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := jsonoutput.NewReader(nil, "1").Read(writeDocument(t, document)); err != nil {
				t.Errorf("read: %v", err)
			}
		})
	}
}

func TestReadRejects(t *testing.T) {
	for name, test := range map[string]struct{ document, want string }{
		"unknown key":    {`{"summary": "added by jq"}`, `unknown field "summary"`},
		"other major":    {`{"$schema": "https://x/shipnotes/v2.0.0/schema/s.json"}`, "written by shipnotes v2"},
		"trailing value": {`{} {}`, "more data after"},
		"not JSON":       {`# Release notes`, "not a shipnotes JSON document"},
	} {
		t.Run(name, func(t *testing.T) {
			path := writeDocument(t, test.document)

			_, err := jsonoutput.NewReader(nil, "1").Read(path)
			if err == nil || !strings.Contains(err.Error(), test.want) || !strings.Contains(err.Error(), path) {
				t.Errorf("error = %v, want it to name %s and say %q", err, path, test.want)
			}
		})
	}
}

func TestReadDevBuildAcceptsEveryMajor(t *testing.T) {
	path := writeDocument(t, `{"$schema": "https://x/shipnotes/v9.0.0/schema/s.json"}`)

	if _, err := jsonoutput.NewReader(nil, "").Read(path); err != nil {
		t.Errorf("read: %v", err)
	}
}

func TestReadDashReadsStdin(t *testing.T) {
	stdin := strings.NewReader(`{"repository_url": "https://github.com/org/repo"}`)

	model, err := jsonoutput.NewReader(stdin, "1").Read("-")
	if err != nil {
		t.Fatalf("read: %v", err)
	}

	if model.RepositoryURL != "https://github.com/org/repo" {
		t.Errorf("repository_url = %q", model.RepositoryURL)
	}

	_, err = jsonoutput.NewReader(strings.NewReader(`{"x": 1}`), "1").Read("-")
	if err == nil || !strings.Contains(err.Error(), "stdin") {
		t.Errorf("error = %v, want it to name stdin", err)
	}
}
