package cli

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/alexander-danilenko/shipnotes/internal/domain/notes"
	"github.com/alexander-danilenko/shipnotes/internal/infrastructure/jsonoutput"
	"github.com/alexander-danilenko/shipnotes/internal/infrastructure/markdown"
	"github.com/alexander-danilenko/shipnotes/templates"
)

// The page's code blocks, in page order: a template is a "django" block, and
// the "markdown" block after it is its output.
var (
	inputBlock    = regexp.MustCompile("(?ms)^```json[^\n]*\n(.*?)^```$")
	templateBlock = regexp.MustCompile("(?ms)^```django[^\n]*\n(.*?)^```$")
	outputBlock   = regexp.MustCompile("(?ms)^```markdown[^\n]*\n(.*?)^```$")
)

// Every template on the website's examples page renders the page's JSON input
// to the output shown under it, and the templates shipnotes ships are there.
func TestWebsiteShowsEveryTemplateWithItsOutput(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "website", "docs", "template-examples.md"))
	if err != nil {
		t.Fatal(err)
	}

	inputs, pageTemplates, outputs := blocks(inputBlock, raw), blocks(templateBlock, raw), blocks(outputBlock, raw)
	if len(inputs) != 1 || len(pageTemplates) == 0 || len(pageTemplates) != len(outputs) {
		t.Fatalf("the page has %d inputs, %d templates and %d outputs; want 1 input and one output per template",
			len(inputs), len(pageTemplates), len(outputs))
	}

	release, err := jsonoutput.NewReader(strings.NewReader(inputs[0]), "1").Read("-")
	if err != nil {
		t.Fatal(err)
	}

	for i, template := range pageTemplates {
		if got := renderExample(t, template, release); got != outputs[i] {
			t.Errorf("template %d on the page renders something else than the output under it:\n%s", i+1, got)
		}
	}

	// Which template on the page each config template uses. The example config
	// sets none, so it stands for the built-in template.
	position := map[string]int{"example": 0, "conventional": 0, "jira_simple": 1, "jira_conventional": 1}

	for _, name := range templates.Names() {
		i, ok := position[name]
		if !ok || i >= len(pageTemplates) {
			t.Errorf("the config template %q is not on the page", name)

			continue
		}

		shipped := loadTemplate(t, name, jiraCredentials()).Markdown.Template
		if got := renderExample(t, shipped, release); got != outputs[i] {
			t.Errorf("%s renders something else than the page shows:\n%s", name, got)
		}

		// The conventional template leaves out the built-in one's case for a
		// config with no groups, so only its output is the same.
		if name != "conventional" && shipped != pageTemplates[i] {
			t.Errorf("the page shows an old version of the template of %s", name)
		}
	}
}

// blocks returns the text inside every code block that pattern matches.
func blocks(pattern *regexp.Regexp, page []byte) []string {
	matches := pattern.FindAllSubmatch(page, -1)
	texts := make([]string, 0, len(matches))

	for _, match := range matches {
		texts = append(texts, string(match[1]))
	}

	return texts
}

// renderExample renders release with one template.
func renderExample(t *testing.T, template string, release notes.ReleaseNotes) string {
	t.Helper()

	renderer, err := markdown.New(template, jsonoutput.New("https://example.com/schema.json"))
	if err != nil {
		t.Fatal(err)
	}

	text, err := renderer.Render(release)
	if err != nil {
		t.Fatal(err)
	}

	return text
}
