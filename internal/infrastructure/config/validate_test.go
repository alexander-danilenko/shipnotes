package config

import (
	"path/filepath"
	"strings"
	"testing"
)

// mustLoad runs gates 1 and 2 and fails the test on any problem.
func mustLoad(t *testing.T, files map[string]string) Files {
	t.Helper()

	loaded, err := LoadFiles(writeFiles(t, files))
	if err != nil {
		t.Fatalf("LoadFiles: %v", err)
	}

	return loaded
}

// gateError asserts err is a *ValidationError at gate and returns it.
func gateError(t *testing.T, err error, gate Gate) *ValidationError {
	t.Helper()

	validationErr, ok := AsValidationError(err)
	if !ok {
		t.Fatalf("err = %v, want a *ValidationError", err)
	}

	if validationErr.Gate != gate {
		t.Fatalf("gate = %v, want %v (%v)", validationErr.Gate, gate, err)
	}

	return validationErr
}

// The removed jira.filter.group key points at the parser that replaced it.
func TestGate1_RemovedFilterGroupPointsAtParser(t *testing.T) {
	dir := writeFiles(t, map[string]string{
		".shipnotes.yml": "jira:\n  filter:\n    jql: fixVersion = earliestUnreleasedVersion(PROJ)\n    group: Outside\n",
	})

	_, err := LoadFiles(dir)

	problems := gateError(t, err, GatePrimary).Problems
	if len(problems) != 1 || problems[0].Path != "jira.filter.group" || problems[0].Line != 4 ||
		!strings.Contains(problems[0].Message, "ticket_filter_mismatch") {
		t.Errorf("problems = %+v, want one on jira.filter.group line 4 naming ticket_filter_mismatch", problems)
	}
}

func TestGate3_RemovedFilterGroupFlagPointsAtParser(t *testing.T) {
	files := mustLoad(t, map[string]string{".shipnotes.yml": "jira:\n  filter:\n    jql: x\n"})

	_, err := Finalize(files, []Override{mustFlag(t, "--jira.filter.group=Outside")})

	problems := gateError(t, err, GateOverrides).Problems
	if len(problems) != 1 || problems[0].Path != "jira.filter.group" ||
		!strings.Contains(problems[0].Message, "ticket_filter_mismatch") {
		t.Errorf("problems = %+v, want one on jira.filter.group naming ticket_filter_mismatch", problems)
	}
}

func TestGate3_TicketFilterMismatchNeedsJira(t *testing.T) {
	files := mustLoad(t, map[string]string{
		".shipnotes.yml": "git:\n  commit_parsers:\n    - ticket_filter_mismatch: true\n      actions: [skip]\n",
	})

	_, err := Finalize(files, nil)

	problems := gateError(t, err, GateOverrides).Problems
	if len(problems) != 1 || problems[0].Path != "git.commit_parsers[0].ticket_filter_mismatch" {
		t.Errorf("problems = %+v, want one on git.commit_parsers[0].ticket_filter_mismatch", problems)
	}
}

// Covers AE4.
func TestGates_TokenInLocalFile(t *testing.T) {
	main := "jira:\n  enabled: true\n  base_url: https://acme.atlassian.net\n  email: me@acme.com\n"

	tests := map[string]struct {
		local   string
		wantErr bool
	}{
		"local file sets the token": {local: "jira:\n  token: secret\n", wantErr: false},
		"no token anywhere":         {local: "jira:\n  enabled: true\n", wantErr: true},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			// Gates 1 and 2 pass with no token anywhere in the files.
			files := mustLoad(t, map[string]string{".shipnotes.yml": main, ".shipnotes.local.yml": test.local})

			config, err := Finalize(files, nil)

			if !test.wantErr {
				if err != nil || config.Jira.Token != "secret" {
					t.Fatalf("err = %v, token = %q; want no error and the local token", err, config.Jira.Token)
				}

				return
			}

			problems := gateError(t, err, GateOverrides).Problems
			if len(problems) != 1 || problems[0].Path != "jira.token" {
				t.Errorf("problems = %+v, want jira.token required", problems)
			}
		})
	}
}

// Covers AE5.
func TestGate3_TicketConditionWithJiraOffNamesParserIndex(t *testing.T) {
	files := mustLoad(t, map[string]string{".shipnotes.yml": `git:
  commit_parsers:
    - subject: /^feat/
      actions: [{add_group: Features}]
    - ticket_status_label: /^done/i
      actions: [{add_group: Done}]
    - ticket_title_not: /hotfix/i
      actions: [{add_group: Other}]
`})

	_, err := Finalize(files, nil)

	problems := gateError(t, err, GateOverrides).Problems
	if len(problems) != 2 || problems[1].Path != "git.commit_parsers[2].ticket_title_not" {
		t.Errorf("problems = %+v, want a second one on git.commit_parsers[2].ticket_title_not", problems)
	}

	if len(problems) < 1 || problems[0].Path != "git.commit_parsers[1].ticket_status_label" || problems[0].Line != 5 {
		t.Errorf("problems = %+v, want one on git.commit_parsers[1].ticket_status_label at line 5", problems)
	}
}

func TestGate1_RegexProblems(t *testing.T) {
	tests := map[string]struct {
		literal  string
		fragment string
	}{
		"lookahead":     {literal: "/foo(?!bar)/i", fragment: "lookahead"},
		"unknown flag":  {literal: "/x/q", fragment: "allowed flags are i, m and s"},
		"empty pattern": {literal: "//", fragment: "empty pattern"},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			parsers := strings.Repeat("    - actions: [skip]\n", 3)

			_, err := LoadFiles(writeFiles(t, map[string]string{
				".shipnotes.yml": "git:\n  commit_parsers:\n" + parsers + "    - subject: '" + test.literal + "'\n      actions: [skip]\n",
			}))

			problems := gateError(t, err, GatePrimary).Problems
			if len(problems) != 1 || problems[0].Path != "git.commit_parsers[3].subject" ||
				!strings.Contains(problems[0].Message, test.fragment) {
				t.Errorf("problems = %+v, want git.commit_parsers[3].subject containing %q", problems, test.fragment)
			}
		})
	}
}

// Covers R14: with Jira off nothing under jira is required.
func TestGate3_JiraOffNeedsNoJiraValues(t *testing.T) {
	files := mustLoad(t, map[string]string{".shipnotes.yml": "jira:\n  base_url: ''\n"})

	if _, err := Finalize(files, nil); err != nil {
		t.Errorf("err = %v, want none", err)
	}
}

func TestGate3_JiraOnRequiresValuesPointingAtEnabled(t *testing.T) {
	files := mustLoad(t, map[string]string{".shipnotes.yml": "{}\n"})
	env := EnvOverrides(func(name string) (string, bool) {
		return "true", name == "SHIPNOTES_JIRA_ENABLED"
	})

	_, err := Finalize(files, env)

	problems := gateError(t, err, GateOverrides).Problems
	paths := make([]string, 0, len(problems))

	for _, problem := range problems {
		paths = append(paths, problem.Path)

		if problem.Source != "env SHIPNOTES_JIRA_ENABLED" {
			t.Errorf("problem %+v: want source env SHIPNOTES_JIRA_ENABLED", problem)
		}
	}

	if got := strings.Join(paths, ","); got != "jira.base_url,jira.email,jira.token" {
		t.Errorf("paths = %s, want jira.base_url,jira.email,jira.token", got)
	}
}

func TestGate3_OverrideTypeErrorNamesOverride(t *testing.T) {
	files := mustLoad(t, map[string]string{".shipnotes.yml": "{}\n"})

	_, err := Finalize(files, []Override{
		mustFlag(t, "--jira.enabled=hunter2"),
		mustFlag(t, `--git.commit_parsers=[{"subjet": "/x/", "actions": ["skip"]}]`),
	})

	problems := gateError(t, err, GateOverrides).Problems
	if len(problems) != 2 ||
		problems[0].Source != "flag --jira.enabled=" || problems[0].Line != 0 ||
		problems[1].Source != "flag --git.commit_parsers=" || problems[1].Path != "git.commit_parsers[0].subjet" {
		t.Errorf("problems = %+v, want a type error from each flag", problems)
	}

	if strings.Contains(err.Error(), "hunter2") {
		t.Errorf("error %q shows the override's value, which may be a secret", err)
	}
}

func TestGate1_ReportsEveryProblemTogether(t *testing.T) {
	_, err := LoadFiles(writeFiles(t, map[string]string{".shipnotes.yml": `jira:
  filter:
    jql: x
git:
  commit_parsers:
    - subject: /(/
      actions: []
    - actions: [{add_group: ""}]
`}))

	problems := gateError(t, err, GatePrimary).Problems

	paths := make([]string, 0, len(problems))
	for _, problem := range problems {
		paths = append(paths, problem.Path)
	}

	want := "git.commit_parsers[0].subject,git.commit_parsers[0].actions,git.commit_parsers[1].actions[0]"
	if got := strings.Join(paths, ","); got != want {
		t.Errorf("paths = %s, want %s", got, want)
	}
}

func TestGate2_ProblemFromLocalFileNamesLocalFile(t *testing.T) {
	dir := writeFiles(t, map[string]string{
		".shipnotes.yml":       "jira:\n  filter:\n    jql: x\n",
		".shipnotes.local.yml": "jira:\n  filter:\n    group: Out\n",
	})

	_, err := LoadFiles(dir)

	problems := gateError(t, err, GateFileSystem).Problems
	if len(problems) != 1 || problems[0].Source != filepath.Join(dir, ".shipnotes.local.yml") || problems[0].Line != 3 {
		t.Errorf("problems = %+v, want one at .shipnotes.local.yml line 3", problems)
	}
}

func TestNodeAt(t *testing.T) {
	root := parseRoot(t, "git:\n  commit_parsers:\n    - subject: [/a/, /b/]\n")

	if node := nodeAt(root, "git.commit_parsers[0].subject[1]"); node == nil || node.Value != "/b/" {
		t.Errorf("nodeAt = %+v, want /b/", node)
	}

	for _, path := range []string{"git.commit_parsers[1]", "git.remote", "git.commit_parsers[x]", "git.commit_parsers.subject"} {
		if node := nodeAt(root, path); node != nil {
			t.Errorf("nodeAt(%q) = %+v, want nil", path, node)
		}
	}
}

func TestGate1_MarkdownTemplateParseErrorNamesTheFileLine(t *testing.T) {
	// The template's text starts on file line 4. Its range is never closed, so
	// Go reports where the text ended: template line 4, after the last newline,
	// which is file line 7.
	config := "groups: []\nmarkdown:\n  template: |\n    # Release notes\n    {{ range $group_name := .groups_order }}\n    ## {{ $group_name }}\n"
	dir := writeFiles(t, map[string]string{".shipnotes.yml": config})

	_, err := LoadFiles(dir)

	problems := gateError(t, err, GatePrimary).Problems
	if len(problems) != 1 {
		t.Fatalf("problems = %+v, want one", problems)
	}

	got := problems[0]
	if got.Path != "markdown.template" || got.Source != filepath.Join(dir, ".shipnotes.yml") || got.Line != 7 ||
		!strings.Contains(got.Message, "template line 4:") {
		t.Errorf("problem = %+v, want markdown.template at .shipnotes.yml line 7, naming template line 4", got)
	}
}

func TestGate1_MarkdownTemplateUnknownFunctionIsAProblem(t *testing.T) {
	dir := writeFiles(t, map[string]string{".shipnotes.yml": "markdown:\n  template: '{{ .commits | shout }}'\n"})

	_, err := LoadFiles(dir)

	problems := gateError(t, err, GatePrimary).Problems
	if len(problems) != 1 || problems[0].Line != 2 || !strings.Contains(problems[0].Message, `"shout" not defined`) {
		t.Errorf("problems = %+v, want one at line 2 naming the unknown function", problems)
	}
}

func TestGate3_MarkdownTemplateFromEnvNamesEnvVar(t *testing.T) {
	files := mustLoad(t, map[string]string{".shipnotes.yml": "groups: []\n"})
	env := EnvOverrides(func(name string) (string, bool) {
		return "{{ range $group_name := .groups_order }}", name == "SHIPNOTES_MARKDOWN_TEMPLATE"
	})

	_, err := Finalize(files, env)

	problems := gateError(t, err, GateOverrides).Problems
	if len(problems) != 1 || problems[0].Source != "env SHIPNOTES_MARKDOWN_TEMPLATE" ||
		!strings.Contains(problems[0].Message, "template line 1:") {
		t.Errorf("problems = %+v, want one from env SHIPNOTES_MARKDOWN_TEMPLATE naming template line 1", problems)
	}
}

func TestGate2_LocalMarkdownTemplateReplacesMain(t *testing.T) {
	files := mustLoad(t, map[string]string{
		".shipnotes.yml":       "markdown:\n  template: main\n",
		".shipnotes.local.yml": "markdown:\n  template: |\n    local\n",
	})

	config, err := Finalize(files, nil)
	if err != nil {
		t.Fatal(err)
	}

	if config.Markdown.Template != "local\n" {
		t.Errorf("markdown.template = %q, want the local file's", config.Markdown.Template)
	}
}

func TestGate3_ReplaceTicketLinkNeedsJira(t *testing.T) {
	files := mustLoad(t, map[string]string{".shipnotes.yml": "jira:\n  replace_ticket_link: true\n"})

	_, err := Finalize(files, nil)

	problems := gateError(t, err, GateOverrides).Problems
	if len(problems) != 1 || problems[0].Path != "jira.replace_ticket_link" {
		t.Errorf("problems = %+v, want one on jira.replace_ticket_link", problems)
	}
}
