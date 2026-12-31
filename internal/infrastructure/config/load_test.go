package config

import (
	"strings"
	"testing"

	"github.com/alexander-danilenko/shipnotes/internal/domain/report"
)

// The notices found before a failure come back with the error: here at gate 3,
// and for an env file that cannot be read.
func TestLoad_ReturnsNoticesWithTheError(t *testing.T) {
	t.Setenv("SHIPNOTES_ENV_FILES", "[]") // Load reads the real environment: no env file of the developer

	unreadable := t.TempDir() // a folder is not a readable env file

	tests := map[string]struct {
		files    map[string]string
		flags    []string
		severity report.Severity
		text     string
	}{
		"a plain token, then gate 3": {
			files:    map[string]string{".shipnotes.yml": "jira:\n  token: s3cret\n"},
			flags:    []string{"--git.no_such_key=x"},
			severity: report.Warning,
			text:     "jira.token is a plain value",
		},
		"a plain token, then a bad env file": {
			files:    map[string]string{".shipnotes.yml": "jira:\n  token: s3cret\n"},
			flags:    []string{`--env_files=["` + unreadable + `"]`},
			severity: report.Warning,
			text:     "jira.token is a plain value",
		},
		"no main file, then gate 3": {
			flags:    []string{"--git.no_such_key=x"},
			severity: report.Note,
			text:     "No .shipnotes.yml found",
		},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			flags := make([]Override, 0, len(test.flags))
			for _, flag := range test.flags {
				flags = append(flags, mustFlag(t, flag))
			}

			_, notices, err := Load(writeFiles(t, test.files), flags)
			if err == nil {
				t.Fatal("err = nil, want an error")
			}

			if len(notices) != 1 || notices[0].Severity != test.severity || !strings.Contains(notices[0].Text, test.text) {
				t.Fatalf("notices = %+v, want one that says %q", notices, test.text)
			}

			if strings.Contains(notices[0].Text+err.Error(), "s3cret") {
				t.Errorf("a message holds the token: %q, %v", notices[0].Text, err)
			}
		})
	}
}
