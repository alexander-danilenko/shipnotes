package config

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// writeFiles creates each name → content file in a fresh temp dir and returns it.
func writeFiles(t *testing.T, files map[string]string) string {
	t.Helper()

	dir := t.TempDir()
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	return dir
}

const fullConfig = `groups:
  - name: Fixes
    description: Bug fixes
  - name: Outside
jira:
  enabled: true
  base_url: https://acme.atlassian.net
  email: me@acme.com
  token: secret
  commit_body_regex: /refs [A-Z]+-[0-9]+/
  projects:
    - FE: Frontend
  filter:
    jql: fixVersion = earliestUnreleasedVersion(PROJ)
routing:
  - subject: /^merge/i
    actions: [skip, break]
  - or:
      - subject: /^fix/i
      - subject: /^hotfix/i
    not:
      body: /wip/
    already_shipped: true
    actions:
      - add_group: Fixes
preprocessors: [github_markdown_links]
git:
  remote: origin
  last_ref: v1.2.0
github:
  repo: acme/widgets
`

func TestLoadFiles_MainOnlyDecodesIntoStructs(t *testing.T) {
	dir := writeFiles(t, map[string]string{".shipnotes.yml": fullConfig})

	files, err := LoadFiles(dir)
	if err != nil {
		t.Fatalf("LoadFiles: %v", err)
	}

	want := Config{
		Groups: []Group{{Name: "Fixes", Description: "Bug fixes"}, {Name: "Outside"}},
		Jira: Jira{
			Enabled:            true,
			BaseURL:            "https://acme.atlassian.net",
			Email:              "me@acme.com",
			Token:              "secret",
			CommitSubjectRegex: DefaultCommitSubjectRegex,
			CommitBodyRegex:    "/refs [A-Z]+-[0-9]+/",
			Projects:           []Project{{Key: "FE", Name: "Frontend"}},
			Filter:             Filter{JQL: "fixVersion = earliestUnreleasedVersion(PROJ)"},
		},
		Routing: []Rule{
			{
				When:    Conditions{{Key: "subject", Regex: "/^merge/i"}},
				Actions: []Action{{Kind: ActionSkip}, {Kind: ActionBreak}},
			},
			{
				When: Conditions{
					{Key: "or", Groups: []Conditions{
						{{Key: "subject", Regex: "/^fix/i"}},
						{{Key: "subject", Regex: "/^hotfix/i"}},
					}},
					{Key: "not", Groups: []Conditions{{{Key: "body", Regex: "/wip/"}}}},
					{Key: "already_shipped", Bool: true},
				},
				Actions: []Action{{Kind: ActionAddGroup, Group: "Fixes"}},
			},
		},
		Preprocessors: []Preprocessor{PreprocessorGithubLinks},
		Git:           Git{Remote: "origin", LastRef: "v1.2.0"},
		Github:        Github{Repo: "acme/widgets"},
	}

	if !reflect.DeepEqual(files.Config, want) {
		t.Errorf("config mismatch\n got: %+v\nwant: %+v", files.Config, want)
	}

	if files.Local != nil {
		t.Errorf("Local = %+v, want nil without a local file", files.Local)
	}

	if files.Merged.Content[0].Line != 1 {
		t.Errorf("first key line = %d, want 1 (nodes keep their line numbers)", files.Merged.Content[0].Line)
	}
}

func TestLoadFiles_YamlSpellingIsFound(t *testing.T) {
	dir := writeFiles(t, map[string]string{
		".shipnotes.yaml":       "github:\n  repo: acme/widgets\n",
		".shipnotes.local.yaml": "git:\n  remote: upstream\n",
	})

	files, err := LoadFiles(dir)
	if err != nil {
		t.Fatalf("LoadFiles: %v", err)
	}

	if files.Config.Github.Repo != "acme/widgets" || files.Config.Git.Remote != "upstream" {
		t.Errorf("config = %+v, want values from both .yaml files", files.Config)
	}
}

func TestLoadFiles_BothSpellingsIsAnError(t *testing.T) {
	for _, base := range []string{".shipnotes", ".shipnotes.local"} {
		t.Run(base, func(t *testing.T) {
			dir := writeFiles(t, map[string]string{
				".shipnotes.yml": "{}\n",
				base + ".yml":    "{}\n",
				base + ".yaml":   "{}\n",
			})

			_, err := LoadFiles(dir)
			if err == nil {
				t.Fatal("LoadFiles: want an error when both spellings exist")
			}

			for _, name := range []string{base + ".yml", base + ".yaml"} {
				if !strings.Contains(err.Error(), name) {
					t.Errorf("error %q does not name %s", err, name)
				}
			}
		})
	}
}

func TestLoadFiles_NoConfigIsNotFound(t *testing.T) {
	dir := writeFiles(t, map[string]string{".shipnotes.local.yml": "{}\n"})

	_, err := LoadFiles(dir)
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
}

func TestLoadFiles_UnknownKeyNamesKeyAndLine(t *testing.T) {
	dir := writeFiles(t, map[string]string{
		".shipnotes.yml": "jira:\n  base_url: https://x\n  enabeld: true\nrouting:\n  - or:\n      - subjet: /x/\n    actions: [skip]\n",
	})

	_, err := LoadFiles(dir)

	validationErr, ok := AsValidationError(err)
	if !ok {
		t.Fatalf("err = %v, want *ValidationError", err)
	}

	path := filepath.Join(dir, ".shipnotes.yml")

	want := []Problem{
		{Gate: GatePrimary, Path: "jira.enabeld", Source: path, Line: 3, Message: "unknown key"},
		{Gate: GatePrimary, Path: "routing[0].or[0].subjet", Source: path, Line: 6, Message: "unknown key"},
	}
	if !reflect.DeepEqual(validationErr.Problems, want) {
		t.Errorf("problems = %+v, want %+v", validationErr.Problems, want)
	}

	if !strings.Contains(err.Error(), ".shipnotes.yml line 3: jira.enabeld: unknown key") {
		t.Errorf("error text %q does not name the file, line and key", err)
	}
}

func TestLoadFiles_LocalFileProblemNamesLocalFile(t *testing.T) {
	dir := writeFiles(t, map[string]string{
		".shipnotes.yml":       "{}\n",
		".shipnotes.local.yml": "jira:\n  enabled: maybe\n",
	})

	_, err := LoadFiles(dir)

	validationErr, ok := AsValidationError(err)
	if !ok {
		t.Fatalf("err = %v, want *ValidationError", err)
	}

	problem := validationErr.Problems[0]
	if validationErr.Gate != GateFileSystem || filepath.Base(problem.Source) != ".shipnotes.local.yml" || problem.Line != 2 {
		t.Errorf("err = %v, want a type error at .shipnotes.local.yml line 2", err)
	}
}

func TestLoadFiles_RoutingActions(t *testing.T) {
	tests := []struct {
		name    string
		actions string
		want    []Action
		wantErr string
	}{
		{name: "bare words", actions: "[skip, break]", want: []Action{{Kind: ActionSkip}, {Kind: ActionBreak}}},
		{
			name:    "add_group map",
			actions: "[{add_group: Fixes}]",
			want:    []Action{{Kind: ActionAddGroup, Group: "Fixes"}},
		},
		{name: "v1 boolean form is rejected", actions: "[{skip: true}]", wantErr: "an action must be"},
		{name: "unknown word", actions: "[stop]", wantErr: `unknown action "stop"`},
		{name: "bare add_group", actions: "[add_group]", wantErr: `unknown action "add_group"`},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			dir := writeFiles(t, map[string]string{
				".shipnotes.yml": "routing:\n  - actions: " + test.actions + "\n",
			})

			files, err := LoadFiles(dir)
			if test.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), test.wantErr) {
					t.Fatalf("err = %v, want it to contain %q", err, test.wantErr)
				}

				return
			}

			if err != nil {
				t.Fatalf("LoadFiles: %v", err)
			}

			if got := files.Config.Routing[0].Actions; !reflect.DeepEqual(got, test.want) {
				t.Errorf("actions = %+v, want %+v", got, test.want)
			}
		})
	}
}

func TestLoadFiles_FilterHasNoApplyKey(t *testing.T) {
	dir := writeFiles(t, map[string]string{".shipnotes.yml": "jira:\n  filter:\n    apply: true\n"})

	_, err := LoadFiles(dir)
	if err == nil || !strings.Contains(err.Error(), "jira.filter.apply: unknown key") {
		t.Fatalf("err = %v, want jira.filter.apply reported as unknown", err)
	}
}

func TestLoadFiles_EmptyFileIsEmptyConfig(t *testing.T) {
	dir := writeFiles(t, map[string]string{".shipnotes.yml": "# nothing yet\n"})

	files, err := LoadFiles(dir)
	if err != nil {
		t.Fatalf("LoadFiles: %v", err)
	}

	if files.Config.Jira.CommitSubjectRegex != DefaultCommitSubjectRegex {
		t.Errorf("commit_subject_regex = %q, want the default", files.Config.Jira.CommitSubjectRegex)
	}
}

func TestLoadFiles_ShapeProblems(t *testing.T) {
	tests := []struct {
		name    string
		file    string
		content string
		want    []string
	}{
		{name: "root is a list", file: ".shipnotes.yml", content: "- a\n", want: []string{"line 1", "must be a YAML map"}},
		{name: "syntax error in main", file: ".shipnotes.yml", content: "jira: [\n", want: []string{".shipnotes.yml"}},
		{name: "syntax error in local", file: ".shipnotes.local.yml", content: "jira: [\n", want: []string{".shipnotes.local.yml"}},
		{name: "bare project key", file: ".shipnotes.yml", content: "jira:\n  projects: [FE]\n", want: []string{"a project must be one"}},
		{
			name:    "two-entry project",
			file:    ".shipnotes.yml",
			content: "jira:\n  projects: [{A: a, B: b}]\n",
			want:    []string{"a project must be one"},
		},
		{
			name:    "project name is a list",
			file:    ".shipnotes.yml",
			content: "jira:\n  projects: [{FE: [x]}]\n",
			want:    []string{"a project must be one"},
		},
		{
			name:    "add_group name is a list",
			file:    ".shipnotes.yml",
			content: "routing:\n  - actions: [{add_group: [a]}]\n",
			want:    []string{"an action must be"},
		},
		{
			// A bad action must not hide the file's other type problems.
			name:    "every problem is reported",
			file:    ".shipnotes.yml",
			content: "jira:\n  enabled: maybe\nrouting:\n  - actions: [stop]\n",
			want:    []string{"line 2", `line 4: unknown action "stop"`},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			files := map[string]string{".shipnotes.yml": "{}\n"}
			files[test.file] = test.content

			_, err := LoadFiles(writeFiles(t, files))

			if _, ok := AsValidationError(err); !ok {
				t.Fatalf("err = %v, want *ValidationError", err)
			}

			for _, want := range test.want {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error %q does not contain %q", err, want)
				}
			}
		})
	}
}

func TestLoadFiles_UnreadableDirIsNotNotFound(t *testing.T) {
	dir := writeFiles(t, map[string]string{".shipnotes.yml": "{}\n"})
	if err := os.Chmod(dir, 0o000); err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })

	_, err := LoadFiles(dir)
	if err == nil || errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v, want a permission error, not ErrNotFound", err)
	}
}
