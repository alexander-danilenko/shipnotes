package markdown_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/alexander-danilenko/shipnotes/internal/infrastructure/markdown"
)

func TestParseTemplate_ErrorCarriesTheTemplateLine(t *testing.T) {
	_, err := markdown.ParseTemplate("# Notes\n\n{{ range $commit := .commits }}\n")

	var templateErr *markdown.TemplateError
	if !errors.As(err, &templateErr) {
		t.Fatalf("err = %v, want a *markdown.TemplateError", err)
	}

	if templateErr.Line != 4 || !strings.Contains(templateErr.Message, "unexpected EOF") {
		t.Errorf("error = line %d %q, want line 4 unexpected EOF", templateErr.Line, templateErr.Message)
	}
}

func TestParseTemplate_JoinJoinsAListWithASeparator(t *testing.T) {
	parsed, err := markdown.ParseTemplate(`{{ .authors | join ", " }}`)
	if err != nil {
		t.Fatal(err)
	}

	var out strings.Builder
	if err := parsed.Execute(&out, map[string]any{"authors": []any{"Jane", "Bob"}}); err != nil {
		t.Fatal(err)
	}

	if out.String() != "Jane, Bob" {
		t.Errorf("join = %q, want %q", out.String(), "Jane, Bob")
	}
}
