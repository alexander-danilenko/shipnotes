package cli

import (
	"reflect"
	"strings"
	"testing"
)

func TestParseArgs(t *testing.T) {
	tests := []struct {
		name          string
		args          []string
		wantRef       string
		wantOutput    string
		wantFormat    string
		wantRepo      string
		wantOverrides []string // the override paths, in order
		wantInit      bool
		wantVersion   bool
		wantErr       string // a substring of the error; "" means no error
	}{
		{name: "no ref", args: nil, wantOutput: "SHIPNOTES.md", wantFormat: "markdown"},
		{name: "ref only", args: []string{"abc1234"}, wantRef: "abc1234", wantOutput: "SHIPNOTES.md", wantFormat: "markdown"},
		{name: "flags before ref", args: []string{"-o", "out.md", "v1.0.0"}, wantRef: "v1.0.0", wantOutput: "out.md", wantFormat: "markdown"},
		{name: "flags after ref", args: []string{"abc1234", "-o", "out.md"}, wantRef: "abc1234", wantOutput: "out.md", wantFormat: "markdown"},
		{name: "long output flag", args: []string{"--output", "x.md", "HEAD"}, wantRef: "HEAD", wantOutput: "x.md", wantFormat: "markdown"},
		{name: "repo-dir flag", args: []string{"HEAD", "--repo-dir", "/tmp/repo"}, wantRef: "HEAD", wantOutput: "SHIPNOTES.md", wantFormat: "markdown", wantRepo: "/tmp/repo"},
		{name: "dash output means stdout", args: []string{"-o", "-"}, wantOutput: "-", wantFormat: "markdown"},
		{name: "long dash output means stdout", args: []string{"--format=json", "--output", "-"}, wantOutput: "-", wantFormat: "json"},
		{name: "json format changes the default output", args: []string{"--format=json"}, wantOutput: "SHIPNOTES.json", wantFormat: "json"},
		{name: "json format keeps an explicit output", args: []string{"--format", "json", "-o", "x.json"}, wantOutput: "x.json", wantFormat: "json"},
		{
			name:          "config overrides around the ref",
			args:          []string{"--jira.filter.jql=fixVersion = earliestUnreleasedVersion(PROJ)", "HEAD", "--routing^=[]", "--groups+=[]"},
			wantRef:       "HEAD",
			wantOutput:    "SHIPNOTES.md",
			wantFormat:    "markdown",
			wantOverrides: []string{"jira.filter.jql", "routing", "groups"},
		},
		{name: "terminator before ref", args: []string{"-o", "x.md", "--", "abc1234"}, wantRef: "abc1234", wantOutput: "x.md", wantFormat: "markdown"},
		{name: "init", args: []string{"init", "conventional"}, wantInit: true, wantOutput: "SHIPNOTES.md", wantFormat: "markdown"},
		{name: "init with repo-dir", args: []string{"init", "jira_simple", "--repo-dir", "/tmp/repo"}, wantInit: true, wantOutput: "SHIPNOTES.md", wantFormat: "markdown", wantRepo: "/tmp/repo"},
		{name: "version long flag", args: []string{"--version"}, wantFormat: "markdown", wantVersion: true},
		{name: "version short flag", args: []string{"-v"}, wantFormat: "markdown", wantVersion: true},
		{name: "init without a template", args: []string{"init"}, wantErr: "init takes one template name (conventional, example,"},
		{name: "init with two names", args: []string{"init", "a", "b"}, wantErr: "init takes one template name"},
		{name: "unknown format", args: []string{"--format=xml"}, wantErr: `invalid --format "xml"`},
		{name: "v1 flag is unknown", args: []string{"--jql=x"}, wantErr: "flag provided but not defined: -jql"},
		{name: "extra positional", args: []string{"a", "b"}, wantErr: "unexpected extra arguments"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			opts, err := parseArgs(tc.args)
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("error = %v, want one containing %q", err, tc.wantErr)
				}

				return
			}

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			var paths []string
			for _, override := range opts.overrides {
				paths = append(paths, override.Path)
			}

			got := []any{opts.ref, opts.outputPath(), opts.format, opts.repoDir, paths, opts.init, opts.showVersion}
			want := []any{tc.wantRef, tc.wantOutput, tc.wantFormat, tc.wantRepo, tc.wantOverrides, tc.wantInit, tc.wantVersion}

			if !tc.wantVersion && !reflect.DeepEqual(got, want) {
				t.Errorf("got  [ref output format repo overrides init version] = %v\nwant %v", got, want)
			}

			if opts.showVersion != tc.wantVersion {
				t.Errorf("showVersion = %v, want %v", opts.showVersion, tc.wantVersion)
			}
		})
	}
}

func TestSplitAtTerminator(t *testing.T) {
	before, after := splitAtTerminator([]string{"-o", "x", "--", "a", "b"})
	if !reflect.DeepEqual(before, []string{"-o", "x"}) || !reflect.DeepEqual(after, []string{"a", "b"}) {
		t.Errorf("got before=%v after=%v", before, after)
	}

	before, after = splitAtTerminator([]string{"HEAD", "-o", "x"})
	if !reflect.DeepEqual(before, []string{"HEAD", "-o", "x"}) || after != nil {
		t.Errorf("without terminator, expected all-before/nil-after, got before=%v after=%v", before, after)
	}
}
