package config

import (
	"strings"
	"testing"
)

func TestCommittedTokenWarning(t *testing.T) {
	tests := []struct {
		name  string
		files map[string]string
		want  bool
	}{
		{"plain token in the main file", map[string]string{".shipnotes.yml": "jira:\n  token: abc\n"}, true},
		{
			"plain token only in the local file",
			map[string]string{".shipnotes.yml": "jira:\n  enabled: true\n", ".shipnotes.local.yml": "jira:\n  token: abc\n"},
			false,
		},
		{"env reference in the main file", map[string]string{".shipnotes.yml": "jira:\n  token: ${JIRA_API_TOKEN}\n"}, false},
		{"no jira section", map[string]string{".shipnotes.yml": "groups: []\n"}, false},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			files, err := LoadFiles(writeFiles(t, test.files))
			if err != nil {
				t.Fatal(err)
			}

			warning, ok := CommittedTokenWarning(files.Main)
			if ok != test.want {
				t.Fatalf("ok = %v (%q), want %v", ok, warning, test.want)
			}

			if ok && !strings.Contains(warning, ".shipnotes.yml") {
				t.Errorf("warning %q should name the file", warning)
			}
		})
	}
}
