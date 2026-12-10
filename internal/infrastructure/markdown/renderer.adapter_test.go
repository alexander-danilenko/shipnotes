package markdown_test

import (
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/alexander-danilenko/shipnotes/internal/domain/notes"
	"github.com/alexander-danilenko/shipnotes/internal/infrastructure/jsonoutput"
	"github.com/alexander-danilenko/shipnotes/internal/infrastructure/markdown"
	"github.com/alexander-danilenko/shipnotes/templates"
)

// update, when set with `go test ./internal/infrastructure/markdown -update`,
// rewrites the golden files from the current template output instead of
// comparing against them. Use it after an intentional change to the template or
// data model, then review the diff before committing.
var update = flag.Bool("update", false, "rewrite golden files instead of comparing")

// testSchemaURL stands in for the versioned schema URL the cli passes.
const testSchemaURL = "https://example.com/shipnotes-output.schema.json"

// loadCase reads the model of one testdata/cases fixture.
func loadCase(t *testing.T, name string) notes.ReleaseNotes {
	t.Helper()

	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "testdata", "cases", name+".json"))
	if err != nil {
		t.Fatalf("read case: %v", err)
	}

	var fixture struct {
		Notes notes.ReleaseNotes `json:"notes"`
	}
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatalf("decode case: %v", err)
	}

	return fixture.Notes
}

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

// render renders a model with templateText; "" here stands for the built-in
// template, which the helper reads from the default config.
func render(t *testing.T, templateText string, model notes.ReleaseNotes) (string, error) {
	t.Helper()

	if templateText == "" {
		templateText = builtInTemplate(t)
	}

	renderer, err := markdown.New(templateText, jsonoutput.New(testSchemaURL))
	if err != nil {
		t.Fatalf("New: %v", err)
	}

	return renderer.Render(model)
}

// mustRender renders and fails the test on an error.
func mustRender(t *testing.T, templateText string, model notes.ReleaseNotes) string {
	t.Helper()

	got, err := render(t, templateText, model)
	if err != nil {
		t.Fatalf("render: %v", err)
	}

	return got
}

// TestRenderMatchesGolden renders every fixture in testdata/cases with the
// built-in template and asserts the output matches its .golden file byte for
// byte. Regenerate them with -update after an intentional rendering change.
func TestRenderMatchesGolden(t *testing.T) {
	paths, err := filepath.Glob(filepath.Join("..", "..", "..", "testdata", "cases", "*.json"))
	if err != nil {
		t.Fatalf("list cases: %v", err)
	}

	for _, path := range paths {
		name := strings.TrimSuffix(filepath.Base(path), ".json")

		t.Run(name, func(t *testing.T) {
			got := mustRender(t, "", loadCase(t, name))
			goldenPath := filepath.Join("..", "..", "..", "testdata", "golden", name+".golden")

			if *update {
				if err := os.WriteFile(goldenPath, []byte(got), 0o600); err != nil {
					t.Fatalf("write golden: %v", err)
				}

				return
			}

			want, err := os.ReadFile(goldenPath)
			if err != nil {
				t.Fatalf("read golden: %v", err)
			}

			if got != string(want) {
				t.Errorf("rendered output does not match golden (run: go test ./internal/infrastructure/markdown -update)"+
					"\n--- got ---\n%s\n--- want ---\n%s", got, want)
			}
		})
	}
}

// TestDefaultTemplateSections pins the built-in layout's rules, which the golden
// files only show by example, so a regenerated golden cannot quietly break them.
func TestDefaultTemplateSections(t *testing.T) {
	tests := []struct {
		name       string
		contain    []string
		notContain []string
	}{
		{
			name:       "multi_group",
			contain:    []string{"### Fixes\n\n- ", "### Reverted\n"},
			notContain: []string{"## Missing tickets", "### Ungrouped"},
		},
		{
			name:    "ungrouped",
			contain: []string{"### Features\n", "### Ungrouped\n\n- "},
		},
		{
			// With no group, the commits are one flat list with no headings.
			name:       "no_groups",
			contain:    []string{"## Changelog\n\n- [`1111111`]("},
			notContain: []string{"###"},
		},
		{
			name:       "jira_filter_missing",
			contain:    []string{"## Missing tickets\n\n- [FE-9](https://acme.atlassian.net/browse/FE-9) - Document the API\n"},
			notContain: []string{"### Ungrouped"},
		},
		{
			name: "conventional_no_jira",
			// A commit with no known author leaves out "by".
			contain:    []string{"- [`1111111`](https://github.com/acme/widgets/commit/1111111aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa) feat: add UTF-8 export (#12) by `Jane Smith, bob`\n", "- [`3333333`](https://github.com/acme/widgets/commit/3333333aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa) feat: dark mode\n"},
			notContain: []string{"/browse/"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := mustRender(t, "", loadCase(t, tt.name))

			for _, want := range tt.contain {
				if !strings.Contains(got, want) {
					t.Errorf("output missing %q\n---\n%s", want, got)
				}
			}

			for _, unwanted := range tt.notContain {
				if strings.Contains(got, unwanted) {
					t.Errorf("output has %q\n---\n%s", unwanted, got)
				}
			}
		})
	}

	// The notes open with the changelog: no title, date or repository line.
	if got := mustRender(t, "", loadCase(t, "multi_group")); !strings.HasPrefix(got, "## Changelog\n\n### ") || strings.Contains(got, "Generated") {
		t.Errorf("notes should start with ## Changelog and its first group:\n%s", got)
	}

	// A commit in two groups is listed under both.
	if got := mustRender(t, "", loadCase(t, "multi_group")); strings.Count(got, "- [`2222222`](") != 2 {
		t.Errorf("multi-group commit should appear twice:\n%s", got)
	}
}

// A user template reads the JSON output by its key names.
func TestUserTemplateReadsTheJSONOutput(t *testing.T) {
	template := "{{ range $group_name := .groups_order }}## {{ $group_name }}\n" +
		"{{ range $commit_hash := (index $.groups $group_name).commits }}- {{ (index $.commits $commit_hash).topic }}\n" +
		"{{ end }}{{ end }}"

	got := mustRender(t, template, loadCase(t, "multi_group"))

	if !strings.HasPrefix(got, "## Fixes\n- fix: retry uploads\n") {
		t.Errorf("output = %q, want group headings with their commits' topics", got)
	}
}

func TestUserTemplateLinksWithoutBuildingURLs(t *testing.T) {
	template := "{{ range $ticket_key := .tickets_order }}{{ $ticket := index $.tickets $ticket_key }}" +
		"[{{ $ticket.key }}]({{ $ticket.url }})\n{{ end }}" +
		"{{ range $commit_hash := .commits_order }}{{ $commit := index $.commits $commit_hash }}" +
		"[`{{ $commit.short_hash }}`]({{ $commit.url }})\n{{ end }}"

	got := mustRender(t, template, loadCase(t, "jira_filter_missing"))

	for _, want := range []string{
		"[FE-1](https://acme.atlassian.net/browse/FE-1)\n",
		"[`1111111`](https://github.com/acme/widgets/commit/1111111bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb)\n",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("output missing %q\n---\n%s", want, got)
		}
	}
}

// The documented jira.fields snippet marks a flagged ticket and leaves the rest alone.
func TestUserTemplateReadsTicketFields(t *testing.T) {
	template := "{{ range $ticket_key := .tickets_order }}{{ $ticket := index $.tickets $ticket_key }}" +
		"{{ $ticket.key }}{{- if $ticket.fields.flagged }} 🚩{{ end }} ({{ $ticket.fields.fix_versions }})\n{{ end }}"

	got := mustRender(t, template, loadCase(t, "ticket_fields"))

	if want := "PROJ-1 🚩 (1.2.0)\nPROJ-2 (1.2.0, 1.2.1)\nPROJ-9 ()\n"; got != want {
		t.Errorf("output = %q, want %q", got, want)
	}
}

func TestUserTemplateMisspelledKeyIsAnError(t *testing.T) {
	got, err := render(t, "{{ range $group_name := .grups_order }}{{ end }}", loadCase(t, "multi_group"))

	if err == nil || !strings.Contains(err.Error(), "grups_order") || got != "" {
		t.Errorf("render = %q, %v; want no output and an error naming grups_order", got, err)
	}
}

func TestUserTemplateSeesSchemaNumbersAndJoin(t *testing.T) {
	template := `{{ index . "$schema" }} {{ $commit := index .commits (index .commits_order 0) }}` +
		`{{ range $pull_request := $commit.pull_requests }}#{{ $pull_request.number }} {{ end }}` +
		`{{ $commit.authors | join ", " }}`

	got := mustRender(t, template, loadCase(t, "jira_filter_missing"))

	if want := testSchemaURL + " #7 Jane Smith"; got != want {
		t.Errorf("output = %q, want %q", got, want)
	}
}
