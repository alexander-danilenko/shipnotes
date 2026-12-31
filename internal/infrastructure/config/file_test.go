package config

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/alexander-danilenko/shipnotes/internal/domain/routing"
)

// defaultSubjectRegex is jira.commit_subject_regex in the default config,
// templates/default.config_template.yml.
const defaultSubjectRegex = "/^[a-z]+-[0-9]+/i"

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

	files, err := loadFiles(dir)
	if err != nil {
		t.Fatalf("loadFiles: %v", err)
	}

	want := Config{
		EnvFiles: []string{".env"},
		Groups:   []Group{{Name: "Fixes", Description: "Bug fixes"}, {Name: "Outside"}},
		Jira: Jira{
			Enabled:            true,
			BaseURL:            "https://acme.atlassian.net",
			Email:              "me@acme.com",
			Token:              "secret",
			CommitSubjectRegex: defaultSubjectRegex,
			CommitBodyRegex:    "/refs [A-Z]+-[0-9]+/",
			Projects:           []Project{{Key: "FE", Name: "Frontend"}},
			Filter:             Filter{JQL: "fixVersion = earliestUnreleasedVersion(PROJ)"},
		},
		Preprocessors: []Preprocessor{PreprocessorGithubLinks},
		FailOn:        []FailCheck{}, // the default config's fail_on: []
		Git:           Git{Remote: "origin", LastRef: "v1.2.0"},
		Github:        Github{Repo: "acme/widgets"},
	}

	// A built condition holds functions and compiled regexps, so the rules are
	// compared apart: their actions by value, their conditions by behaviour.
	got := files.Config
	rules := got.Routing
	got.Routing = nil

	// The default config's built-in template is checked by the golden tests.
	if got.Markdown.Template == "" {
		t.Error("markdown.template is empty, want the built-in template")
	}

	want.Markdown = got.Markdown

	if !reflect.DeepEqual(got, want) {
		t.Errorf("config mismatch\n got: %+v\nwant: %+v", got, want)
	}

	if len(rules) != 2 {
		t.Fatalf("got %d routing rules, want 2", len(rules))
	}

	wantActions := [][]routing.Action{{{Kind: routing.Skip}, {Kind: routing.Break}}, {{Kind: routing.AddGroup, Group: "Fixes"}}}
	for i, rule := range rules {
		if !reflect.DeepEqual(rule.Actions, wantActions[i]) {
			t.Errorf("routing[%d] actions = %+v, want %+v", i, rule.Actions, wantActions[i])
		}
	}

	commits := []struct {
		commit routing.Commit
		want   [2]bool // whether rule 0 and rule 1 hold
	}{
		{routing.Commit{Subject: "Merge branch x"}, [2]bool{true, false}},
		{routing.Commit{Subject: "fix: y", AlreadyShipped: true}, [2]bool{false, true}},
		{routing.Commit{Subject: "hotfix: y", AlreadyShipped: true}, [2]bool{false, true}},
		{routing.Commit{Subject: "fix: y", Body: "fix: y\n\nwip", AlreadyShipped: true}, [2]bool{false, false}},
		{routing.Commit{Subject: "fix: y"}, [2]bool{false, false}},
		{routing.Commit{Subject: "feat: y", AlreadyShipped: true}, [2]bool{false, false}},
	}
	for _, test := range commits {
		for i, rule := range rules {
			if got := rule.When.Holds(test.commit); got != test.want[i] {
				t.Errorf("routing[%d] holds for %+v = %v, want %v", i, test.commit, got, test.want[i])
			}
		}
	}

	if files.Local != nil {
		t.Errorf("Local = %+v, want nil without a local file", files.Local)
	}

	if key := files.Merged.Content[mapValueIndex(files.Merged, "groups")-1]; key.Line != 1 {
		t.Errorf("groups key line = %d, want 1 (nodes keep their line numbers)", key.Line)
	}
}

func TestLoadFiles_YamlSpellingIsFound(t *testing.T) {
	dir := writeFiles(t, map[string]string{
		".shipnotes.yaml":       "github:\n  repo: acme/widgets\n",
		".shipnotes.local.yaml": "git:\n  remote: upstream\n",
	})

	files, err := loadFiles(dir)
	if err != nil {
		t.Fatalf("loadFiles: %v", err)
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

			_, err := loadFiles(dir)
			if err == nil {
				t.Fatal("loadFiles: want an error when both spellings exist")
			}

			for _, name := range []string{base + ".yml", base + ".yaml"} {
				if !strings.Contains(err.Error(), name) {
					t.Errorf("error %q does not name %s", err, name)
				}
			}
		})
	}
}

// With no .shipnotes.yml the default applies, and the local file still layers
// over it.
func TestLoadFiles_NoMainFileLayersOverTheDefault(t *testing.T) {
	dir := writeFiles(t, map[string]string{".shipnotes.local.yml": "git:\n  remote: upstream\n"})

	files, err := loadFiles(dir)
	if err != nil {
		t.Fatalf("loadFiles: %v", err)
	}

	if files.Main != nil {
		t.Errorf("Main = %+v, want nil without .shipnotes.yml", files.Main)
	}

	if got := files.Config.Git.Remote; got != "upstream" {
		t.Errorf("git.remote = %q, want upstream from the local file", got)
	}

	if got := files.Config.Jira.CommitSubjectRegex; got != defaultSubjectRegex {
		t.Errorf("commit_subject_regex = %q, want the default", got)
	}
}

// The default config alone passes all three gates, and holds no group or rule.
func TestDefaultConfigAlonePassesEveryGate(t *testing.T) {
	files, err := loadFiles(t.TempDir())
	if err != nil {
		t.Fatalf("gates 1-2: %v", err)
	}

	config, err := finalize(files, nil)
	if err != nil {
		t.Fatalf("gate 3: %v", err)
	}

	if len(config.Groups) != 0 || len(config.Routing) != 0 || config.Jira.Enabled {
		t.Errorf("config = %+v, want no groups, no routing and Jira off", config)
	}

	if !reflect.DeepEqual(config.EnvFiles, []string{".env"}) || config.Markdown.Template == "" {
		t.Errorf("env_files = %v, template %q; want [.env] and the built-in template",
			config.EnvFiles, config.Markdown.Template)
	}
}

// An empty markdown.template replaces the default whole, and fails at the gate
// that brings it in, naming the key and its source.
func TestEmptyMarkdownTemplateIsAnError(t *testing.T) {
	t.Run("in the main file", func(t *testing.T) {
		dir := writeFiles(t, map[string]string{".shipnotes.yml": "markdown:\n  template: \"\"\n"})

		_, err := loadFiles(dir)
		if err == nil || !strings.Contains(err.Error(), ".shipnotes.yml line 2: markdown.template: must not be empty") {
			t.Fatalf("err = %v, want markdown.template named with its file and line", err)
		}
	})

	t.Run("in a flag", func(t *testing.T) {
		files, err := loadFiles(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}

		override, ok := FlagOverride("--markdown.template=")
		if !ok {
			t.Fatal("--markdown.template= is not an override")
		}

		_, err = finalize(files, []Override{override})
		if err == nil || !strings.Contains(err.Error(), "flag --markdown.template=: markdown.template: must not be empty") {
			t.Fatalf("err = %v, want markdown.template named with its flag", err)
		}
	})
}

// A problem in the embedded default names it, with its file name and line.
func TestProblemInTheDefaultNamesIt(t *testing.T) {
	problem := Problem{Path: "jira.enabled", Source: DefaultSource, Line: 3, Message: "x"}

	if got, want := problem.String(), "built-in default (default.config_template.yml:3): jira.enabled: x"; got != want {
		t.Errorf("String() = %q, want %q", got, want)
	}
}

// A top-level key typo fails the file's own check, before the rule walk runs,
// so a routing problem in the same file is reported once the typo is fixed.
func TestLoadFiles_UnknownKeyNamesKeyAndLine(t *testing.T) {
	const routingWithTypo = "routing:\n  - or:\n      - subjet: /x/\n    actions: [skip]\n"

	tests := map[string]struct {
		config string
		want   Problem
		text   string
	}{
		"a top-level key, first": {
			config: "jira:\n  base_url: https://x\n  enabeld: true\n" + routingWithTypo,
			want:   Problem{Gate: GatePrimary, Path: "jira.enabeld", Line: 3, Message: "unknown key"},
			text:   ".shipnotes.yml line 3: jira.enabeld: unknown key",
		},
		"a routing key, once the typo is fixed": {
			config: "jira:\n  base_url: https://x\n  enabled: true\n" + routingWithTypo,
			want:   Problem{Gate: GatePrimary, Path: "routing[0].or[0].subjet", Line: 6, Message: "unknown key"},
			text:   ".shipnotes.yml line 6: routing[0].or[0].subjet: unknown key",
		},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			dir := writeFiles(t, map[string]string{".shipnotes.yml": test.config})

			_, err := loadFiles(dir)

			validationErr, ok := AsValidationError(err)
			if !ok {
				t.Fatalf("err = %v, want *ValidationError", err)
			}

			want := test.want
			want.Source = filepath.Join(dir, ".shipnotes.yml")

			if !reflect.DeepEqual(validationErr.Problems, []Problem{want}) {
				t.Errorf("problems = %+v, want %+v", validationErr.Problems, want)
			}

			if !strings.Contains(err.Error(), test.text) {
				t.Errorf("error text %q does not name the file, line and key", err)
			}
		})
	}
}

func TestLoadFiles_LocalFileProblemNamesLocalFile(t *testing.T) {
	dir := writeFiles(t, map[string]string{
		".shipnotes.yml":       "{}\n",
		".shipnotes.local.yml": "jira:\n  enabled: maybe\n",
	})

	_, err := loadFiles(dir)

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
		want    []routing.Action
		wantErr string
	}{
		{name: "bare words", actions: "[skip, break]", want: []routing.Action{{Kind: routing.Skip}, {Kind: routing.Break}}},
		{
			name:    "add_group map",
			actions: "[{add_group: Fixes}]",
			want:    []routing.Action{{Kind: routing.AddGroup, Group: "Fixes"}},
		},
		{
			name:    "tag map",
			actions: "[{tag: breaking}]",
			want:    []routing.Action{{Kind: routing.Tag, Tag: "breaking"}},
		},
		{
			name:    "fail map",
			actions: `[{fail: "not in this release"}]`,
			want:    []routing.Action{{Kind: routing.Fail, Reason: "not in this release"}},
		},
		{name: "bare fail", actions: "[fail]", wantErr: `unknown action "fail"`},
		{name: "skip is not a map key", actions: "[{skip: x}]", wantErr: "an action must be"},
		{name: "v1 boolean form is rejected", actions: "[{skip: true}]", wantErr: "an action must be"},
		{name: "unknown word", actions: "[stop]", wantErr: `unknown action "stop"`},
		{name: "bare add_group", actions: "[add_group]", wantErr: `unknown action "add_group"`},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			dir := writeFiles(t, map[string]string{
				".shipnotes.yml": "routing:\n  - actions: " + test.actions + "\n",
			})

			files, err := loadFiles(dir)
			if test.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), test.wantErr) {
					t.Fatalf("err = %v, want it to contain %q", err, test.wantErr)
				}

				return
			}

			if err != nil {
				t.Fatalf("loadFiles: %v", err)
			}

			if got := files.Config.Routing[0].Actions; !reflect.DeepEqual(got, test.want) {
				t.Errorf("actions = %+v, want %+v", got, test.want)
			}
		})
	}
}

// An action the decoder cannot read names its file and line, and hides no other
// problem in the list.
func TestLoadFiles_UnknownActionProblems(t *testing.T) {
	dir := writeFiles(t, map[string]string{
		".shipnotes.yml": "routing:\n  - actions:\n      - skip\n      - stop\n      - foo: x\n",
	})

	_, err := loadFiles(dir)

	source := filepath.Join(dir, ".shipnotes.yml")
	want := []Problem{
		{
			Gate: GatePrimary, Source: source, Line: 4,
			Message: `unknown action "stop" (want skip, break, add_group: <name>, tag: <name> or fail: <reason>)`,
		},
		{
			Gate: GatePrimary, Source: source, Line: 5,
			Message: "an action must be skip, break, add_group: <name>, tag: <name> or fail: <reason>",
		},
	}

	if got := gateError(t, err, GatePrimary).Problems; !reflect.DeepEqual(got, want) {
		t.Errorf("problems = %+v, want %+v", got, want)
	}
}

func TestLoadFiles_FilterHasNoApplyKey(t *testing.T) {
	dir := writeFiles(t, map[string]string{".shipnotes.yml": "jira:\n  filter:\n    apply: true\n"})

	_, err := loadFiles(dir)
	if err == nil || !strings.Contains(err.Error(), "jira.filter.apply: unknown key") {
		t.Fatalf("err = %v, want jira.filter.apply reported as unknown", err)
	}
}

func TestLoadFiles_EmptyFileIsEmptyConfig(t *testing.T) {
	dir := writeFiles(t, map[string]string{".shipnotes.yml": "# nothing yet\n"})

	files, err := loadFiles(dir)
	if err != nil {
		t.Fatalf("loadFiles: %v", err)
	}

	if files.Config.Jira.CommitSubjectRegex != defaultSubjectRegex {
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

			_, err := loadFiles(writeFiles(t, files))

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

// yaml.v3 quotes the config value in these errors, and the value may be a
// secret under the wrong key. The problem keeps the line, when yaml.v3 gives
// one, and the expected type.
func TestLoadFiles_YAMLErrorHidesTheValue(t *testing.T) {
	const anchorMessage = "yaml: unknown anchor referenced; put a value that starts with * in quotes"

	tests := map[string]struct {
		content string
		line    int
		message string
	}{
		"short value for a map": {
			content: "jira: hunter2\n", line: 1,
			message: "wrong type of value for this key: want config.Jira",
		},
		"long value, which yaml.v3 cuts": {
			content: "git:\n  remote: x\njira: hunter2-and-more\n", line: 3,
			message: "wrong type of value for this key: want config.Jira",
		},
		"value that looks like the end of the message": {
			content: "jira: \"` into hunter2\"\n", line: 1,
			message: "wrong type of value for this key: want config.Jira",
		},
		"value read as a tag": {
			content: "jira:\n  enabled: !hunter2 x\n", line: 2,
			message: "wrong type of value for this key: want bool",
		},
		"value inside a routing rule": {
			content: "routing:\n  - actions: hunter2\n", line: 2,
			message: "wrong type of value for this key: want []config.Action",
		},
		"value that does not fit its tag": {
			content: "jira:\n  enabled: !!bool hunter2\n",
			message: "wrong type of value for this key: want !!bool",
		},
		"duplicate key inside a value": {
			content: "jira:\n  token:\n    hunter2: a\n    hunter2: b\n", line: 4,
			message: "this key is already defined at line 3",
		},
		"value read as an alias": {
			content: "jira:\n  token: *hunter2-and-more\n",
			message: anchorMessage,
		},
		"anchor that contains itself": {
			// The << key is reported as unknown too, before this problem.
			content: "jira: &hunter2\n  <<: *hunter2\n",
			message: "yaml: the value of an anchor contains itself",
		},
	}

	for name, test := range tests {
		for file, gate := range map[string]Gate{".shipnotes.yml": GatePrimary, ".shipnotes.local.yml": GateFileSystem} {
			t.Run(name+" in "+file, func(t *testing.T) {
				dir := writeFiles(t, map[string]string{file: test.content})

				_, err := loadFiles(dir)

				problems := gateError(t, err, gate).Problems

				want := Problem{Gate: gate, Source: filepath.Join(dir, file), Line: test.line, Message: test.message}
				if got := problems[len(problems)-1]; got != want {
					t.Errorf("last problem = %+v, want %+v", got, want)
				}

				if strings.Contains(err.Error(), "hunter2") {
					t.Errorf("error %q prints the value", err)
				}
			})
		}
	}
}

func TestLoadFiles_UnreadableDirIsAnError(t *testing.T) {
	dir := writeFiles(t, map[string]string{".shipnotes.yml": "{}\n"})
	if err := os.Chmod(dir, 0o000); err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = os.Chmod(dir, 0o700) })

	_, err := loadFiles(dir)
	if err == nil {
		t.Fatal("err = nil, want a permission error, not a run on the default alone")
	}
}
