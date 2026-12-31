package cli

import (
	"reflect"
	"slices"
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
		{name: "init", args: []string{"init", "conventional"}, wantInit: true, wantOutput: "SHIPNOTES.md"},
		{name: "init with repo-dir", args: []string{"init", "jira_simple", "--repo-dir", "/tmp/repo"}, wantInit: true, wantOutput: "SHIPNOTES.md", wantRepo: "/tmp/repo"},
		{name: "version long flag", args: []string{"--version"}, wantFormat: "markdown", wantVersion: true},
		{name: "version short flag", args: []string{"-v"}, wantFormat: "markdown", wantVersion: true},
		{name: "init without a template", args: []string{"init"}, wantErr: "init takes one template name (conventional, example,"},
		{name: "init with two names", args: []string{"init", "a", "b"}, wantErr: "init takes one template name"},
		{name: "unknown format", args: []string{"--format=xml"}, wantErr: `invalid --format "xml"`},
		{name: "v1 flag is unknown", args: []string{"--jql=x"}, wantErr: "flag provided but not defined: -jql"},
		{name: "extra positional", args: []string{"a", "b"}, wantErr: "unexpected extra arguments"},
		{name: "a branch named render after the terminator", args: []string{"--", "render"}, wantRef: "render", wantOutput: "SHIPNOTES.md", wantFormat: "markdown"},
		{name: "init with a format", args: []string{"init", "conventional", "--format=xml"}, wantErr: "init takes one template name"},
		{name: "init with a template file", args: []string{"init", "conventional", "--template", "qa.tmpl"}, wantErr: "init takes one template name"},
		{name: "init with a workdir", args: []string{"init", "conventional", "--workdir", "backend"}, wantErr: "init takes one template name"},
		{name: "empty workdir", args: []string{"--workdir", ""}, wantErr: "-workdir: the folder is empty; write . for the repository directory"},
		{name: "template without render", args: []string{"--template", "qa.tmpl"}, wantErr: "--template works only with render"},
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

func TestParseWorkdirs(t *testing.T) {
	opts, err := parseArgs([]string{"--workdir", "./backend", "v1.0.0", "--workdir=docs/backend"})
	if err != nil {
		t.Fatal(err)
	}

	if want := []string{"./backend", "docs/backend"}; !slices.Equal(opts.workdirs, want) || opts.ref != "v1.0.0" {
		t.Errorf("workdirs = %q, ref = %q; want %q and v1.0.0", opts.workdirs, opts.ref, want)
	}
}

func TestParseRenderArgs(t *testing.T) {
	tests := []struct {
		name         string
		args         []string
		wantInput    string
		wantOutput   string
		wantTemplate string
		wantErr      string // a substring of the error; "" means no error
	}{
		{name: "file", args: []string{"render", "notes.json"}, wantInput: "notes.json", wantOutput: "SHIPNOTES.md"},
		{name: "stdin to stdout", args: []string{"render", "-", "-o", "-"}, wantInput: "-", wantOutput: "-"},
		{name: "template and override", args: []string{"render", "--template", "qa.tmpl", "n.json", "--github.repo=org/repo"}, wantInput: "n.json", wantOutput: "SHIPNOTES.md", wantTemplate: "qa.tmpl"},
		{name: "no input", args: []string{"render"}, wantErr: "render takes one input"},
		{name: "two inputs", args: []string{"render", "a.json", "b.json"}, wantErr: "render takes one input"},
		{name: "format", args: []string{"render", "n.json", "--format=json"}, wantErr: "takes no --format"},
		{name: "workdir", args: []string{"render", "n.json", "--workdir=backend"}, wantErr: "takes no --workdir"},
		{name: "explicit markdown format", args: []string{"render", "n.json", "--format=markdown"}, wantErr: "takes no --format"},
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

			got := []any{opts.render, opts.input, opts.outputPath(), opts.templateFile, opts.ref}
			want := []any{true, tc.wantInput, tc.wantOutput, tc.wantTemplate, ""}

			if !reflect.DeepEqual(got, want) {
				t.Errorf("got  [render input output template ref] = %v\nwant %v", got, want)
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
