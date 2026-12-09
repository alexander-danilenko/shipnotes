package cli

import (
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"testing"

	"github.com/alexander-danilenko/shipnotes/internal/domain/notes"
	"github.com/alexander-danilenko/shipnotes/internal/infrastructure/config"
	"github.com/alexander-danilenko/shipnotes/internal/infrastructure/jsonoutput"
	"github.com/alexander-danilenko/shipnotes/internal/infrastructure/markdown"
	"github.com/alexander-danilenko/shipnotes/templates"
)

// updateGolden, set with `go test ./internal/cli -update`, rewrites the
// template_*.golden files instead of comparing against them.
var updateGolden = flag.Bool("update", false, "rewrite golden files instead of comparing")

// Every config template's Markdown renders a release whose tickets span two
// groups, with ungrouped commits and a missing ticket, byte for byte as its
// golden file records.
func TestEveryTemplateRendersItsMarkdown(t *testing.T) {
	credentials := jiraCredentials()
	release := loadReleaseCase(t, "tickets_across_groups")

	for _, name := range templates.Names() {
		t.Run(name, func(t *testing.T) {
			cfg := loadTemplate(t, name, credentials)
			if cfg.Markdown.Template == "" {
				t.Fatal("the template sets no markdown.template")
			}

			renderer, err := markdown.New(cfg.Markdown.Template, jsonoutput.New("https://example.com/schema.json"))
			if err != nil {
				t.Fatal(err)
			}

			got, err := renderer.Render(release)
			if err != nil {
				t.Fatalf("render: %v", err)
			}

			goldenPath := filepath.Join("..", "..", "testdata", "golden", "template_"+name+".golden")
			if *updateGolden {
				if err := os.WriteFile(goldenPath, []byte(got), 0o600); err != nil {
					t.Fatal(err)
				}

				return
			}

			want, err := os.ReadFile(goldenPath)
			if err != nil {
				t.Fatal(err)
			}

			if got != string(want) {
				t.Errorf("Markdown does not match %s (run: go test ./internal/cli -update)\n--- got ---\n%s",
					goldenPath, got)
			}
		})
	}
}

// The templates without Jira carry the built-in template, so editing one
// starts from what shipnotes does by default.
func TestTemplatesWithoutJiraCarryTheBuiltInTemplate(t *testing.T) {
	for _, name := range []string{"conventional", "example"} {
		if got := loadTemplate(t, name, jiraCredentials()).Markdown.Template; got != markdown.DefaultTemplate() {
			t.Errorf("%s: markdown.template differs from the built-in template:\n%s", name, got)
		}
	}
}

// jiraCredentials sets the Jira email and token the templates leave to the
// environment, so a template with Jira on passes gate 3.
func jiraCredentials() []config.Override {
	return config.EnvOverrides(func(name string) (string, bool) {
		values := map[string]string{"SHIPNOTES_JIRA_EMAIL": "me@acme.com", "SHIPNOTES_JIRA_TOKEN": "t"}
		value, ok := values[name]

		return value, ok
	})
}

// loadReleaseCase reads the model of one testdata/cases fixture.
func loadReleaseCase(t *testing.T, name string) notes.ReleaseNotes {
	t.Helper()

	raw, err := os.ReadFile(filepath.Join("..", "..", "testdata", "cases", name+".json"))
	if err != nil {
		t.Fatal(err)
	}

	var fixture struct {
		Notes notes.ReleaseNotes `json:"notes"`
	}
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatal(err)
	}

	return fixture.Notes
}
