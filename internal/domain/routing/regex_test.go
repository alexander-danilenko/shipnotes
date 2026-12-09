package routing_test

import (
	"strings"
	"testing"

	"github.com/alexander-danilenko/shipnotes/internal/domain/routing"
)

func TestParseRegex(t *testing.T) {
	cases := []struct {
		name    string
		literal string
		text    string
		want    bool
	}{
		{"no flags is case-sensitive", "/^fix/", "Fix: bug", false},
		{"i flag is case-insensitive", "/^fix/i", "FIX: bug", true},
		{"s flag lets dot match a newline", "/a.b/s", "a\nb", true},
		{"m flag anchors at each line", "/^b$/m", "a\nb", true},
		{"several flags combine", "/^B$/im", "a\nb", true},
		{"a slash inside the pattern is kept", `/^a\/b/`, "a/b", true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			re, err := routing.ParseRegex(tc.literal)
			if err != nil {
				t.Fatalf("ParseRegex(%q) returned error: %v", tc.literal, err)
			}

			if got := re.MatchString(tc.text); got != tc.want {
				t.Errorf("ParseRegex(%q).MatchString(%q) = %v, want %v", tc.literal, tc.text, got, tc.want)
			}
		})
	}
}

func TestParseRegexRejects(t *testing.T) {
	cases := []struct {
		name    string
		literal string
		wantErr string
	}{
		{"missing slashes", "^fix", "/pattern/flags"},
		{"only an opening slash", "/^fix", "/pattern/flags"},
		{"a lone slash", "/", "/pattern/flags"},
		{"empty text", "", "/pattern/flags"},
		{"unknown flag", "/a/x", `unknown flag "x"`},
		{"pattern RE2 rejects", "/(?!done)/", "invalid"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := routing.ParseRegex(tc.literal)
			if err == nil {
				t.Fatalf("ParseRegex(%q) returned no error", tc.literal)
			}

			if !strings.Contains(err.Error(), tc.wantErr) {
				t.Errorf("ParseRegex(%q) error = %q, want it to contain %q", tc.literal, err, tc.wantErr)
			}
		})
	}
}
