package markdown_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/alexander-danilenko/shipnotes/internal/infrastructure/markdown"
)

func TestParseTemplate_ErrorCarriesTheTemplateLine(t *testing.T) {
	tests := []struct {
		name     string
		template string
		line     int
		message  string
	}{
		{"unclosed loop", "# Notes\n\n{% for commit_hash in commits_order %}\n", 3, "unexpected end of input"},
		{"incomplete tag", "# Notes\n{% if %}\n", 2, "unexpected end of block"},
		{"invalid character", "# Notes\n{{ $commits }}\n", 2, "unexpected character '$'"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := markdown.ParseTemplate(tt.template)

			var templateErr *markdown.TemplateError
			if !errors.As(err, &templateErr) {
				t.Fatalf("err = %v, want a *markdown.TemplateError", err)
			}

			if templateErr.Line != tt.line || !strings.Contains(templateErr.Message, tt.message) {
				t.Errorf("error = line %d %q, want line %d %q", templateErr.Line, templateErr.Message, tt.line, tt.message)
			}
		})
	}
}
