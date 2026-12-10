package config

import (
	"path/filepath"
	"slices"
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

// The removed jira.filter.group key points at the routing rule that replaced it.
func TestGate1_RemovedFilterGroupPointsAtRoutingRule(t *testing.T) {
	dir := writeFiles(t, map[string]string{
		".shipnotes.yml": "jira:\n  filter:\n    jql: fixVersion = earliestUnreleasedVersion(PROJ)\n    group: Outside\n",
	})

	_, err := LoadFiles(dir)

	problems := gateError(t, err, GatePrimary).Problems
	if len(problems) != 1 || problems[0].Path != "jira.filter.group" || problems[0].Line != 4 ||
		!strings.Contains(problems[0].Message, "ticket_filter_match: false") {
		t.Errorf("problems = %+v, want one on jira.filter.group line 4 naming ticket_filter_match: false", problems)
	}
}

func TestGate3_RemovedFilterGroupFlagPointsAtRoutingRule(t *testing.T) {
	files := mustLoad(t, map[string]string{".shipnotes.yml": "jira:\n  filter:\n    jql: x\n"})

	_, err := Finalize(files, []Override{mustFlag(t, "--jira.filter.group=Outside")})

	problems := gateError(t, err, GateOverrides).Problems
	if len(problems) != 1 || problems[0].Path != "jira.filter.group" ||
		!strings.Contains(problems[0].Message, "ticket_filter_match: false") {
		t.Errorf("problems = %+v, want one on jira.filter.group naming ticket_filter_match: false", problems)
	}
}

// Each key routing and preprocessors replaced is unknown, with a pointer.
func TestGate1_RemovedKeysPointAtReplacement(t *testing.T) {
	tests := map[string]struct {
		content string
		path    string
		pointer string
	}{
		"commit parsers": {"git:\n  commit_parsers: []\n", "git.commit_parsers", "`routing:`"},
		"pr links":       {"github:\n  replace_pr_links: true\n", "github.replace_pr_links", "github_markdown_links"},
		"hash links":     {"github:\n  replace_hash_links: true\n", "github.replace_hash_links", "github_markdown_links"},
		"ticket links":   {"jira:\n  replace_ticket_link: true\n", "jira.replace_ticket_link", "jira_markdown_links"},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := LoadFiles(writeFiles(t, map[string]string{".shipnotes.yml": test.content}))

			problems := gateError(t, err, GatePrimary).Problems
			if len(problems) != 1 || problems[0].Path != test.path ||
				!strings.HasPrefix(problems[0].Message, "unknown key") || !strings.Contains(problems[0].Message, test.pointer) {
				t.Errorf("problems = %+v, want an unknown key at %s naming %s", problems, test.path, test.pointer)
			}
		})
	}
}

func TestGate1_RoutingShapeProblems(t *testing.T) {
	tests := map[string]struct {
		rule     string
		path     string
		fragment string
	}{
		"a list where one regex belongs": {"subject: [/a/, /b/]", "routing[0].subject", "one regex"},
		"an empty or":                    {"or: []", "routing[0].or", "non-empty list"},
		"an and that is not a list":      {"and: {subject: /a/}", "routing[0].and", "non-empty list"},
		"an empty not":                   {"not: {}", "routing[0].not", "at least one condition"},
		"a non-bool flag":                {"already_shipped: yes please", "routing[0].already_shipped", "true or false"},
		"an unknown key deep inside":     {"not: {or: [{subjet: /a/}]}", "routing[0].not.or[0].subjet", "unknown key"},
		"actions inside a condition map": {"or: [{actions: [skip]}]", "routing[0].or[0].actions", "unknown key"},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := LoadFiles(writeFiles(t, map[string]string{
				".shipnotes.yml": "routing:\n  - " + test.rule + "\n    actions: [skip]\n",
			}))

			problems := gateError(t, err, GatePrimary).Problems
			if len(problems) != 1 || problems[0].Path != test.path || problems[0].Line != 2 ||
				!strings.Contains(problems[0].Message, test.fragment) {
				t.Errorf("problems = %+v, want one at line 2, %s containing %q", problems, test.path, test.fragment)
			}
		})
	}
}

// A rule's id is its name when set, else its place in the list, so a named
// rule keeps its id when a rule is inserted above it.
func TestRuleIDs(t *testing.T) {
	tests := map[string]struct {
		routing string
		want    []string
	}{
		"named and unnamed": {
			"  - actions: [skip]\n  - name: deps\n    actions: [skip]\n  - actions: [break]\n",
			[]string{"routing[0]", "deps", "routing[2]"},
		},
		"a rule inserted above": {
			"  - actions: [break]\n  - actions: [skip]\n  - name: deps\n    actions: [skip]\n",
			[]string{"routing[0]", "routing[1]", "deps"},
		},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			cfg, err := Finalize(mustLoad(t, map[string]string{".shipnotes.yml": "routing:\n" + test.routing}), nil)
			if err != nil {
				t.Fatalf("Finalize: %v", err)
			}

			got := make([]string, 0, len(cfg.Routing))
			for _, rule := range cfg.Routing {
				got = append(got, rule.ID)
			}

			if strings.Join(got, ",") != strings.Join(test.want, ",") {
				t.Errorf("ids = %v, want %v", got, test.want)
			}
		})
	}
}

func TestGate1_RuleNameProblems(t *testing.T) {
	tests := map[string]struct {
		routing  string
		path     string
		line     int
		fragment string
	}{
		"not the name pattern": {
			"  - name: Deps Bump\n    actions: [skip]\n", "routing[0].name", 2, "must match",
		},
		"a leading dash": {
			"  - name: -deps\n    actions: [skip]\n", "routing[0].name", 2, "must match",
		},
		"not a single value": {
			"  - name: [deps]\n    actions: [skip]\n", "routing[0].name", 2, "must match",
		},
		"used twice": {
			"  - name: deps\n    actions: [skip]\n  - name: deps\n    actions: [break]\n",
			"routing[1].name", 4, "already names routing[0]",
		},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := LoadFiles(writeFiles(t, map[string]string{".shipnotes.yml": "routing:\n" + test.routing}))

			problems := gateError(t, err, GatePrimary).Problems
			if len(problems) != 1 || problems[0].Path != test.path || problems[0].Line != test.line ||
				!strings.Contains(problems[0].Message, test.fragment) {
				t.Errorf("problems = %+v, want one at line %d, %s containing %q", problems, test.line, test.path, test.fragment)
			}
		})
	}
}

// A name added by an override is checked at gate 3, against the file's names.
func TestGate3_RuleNameFromFlagIsCheckedAgainstTheFile(t *testing.T) {
	files := mustLoad(t, map[string]string{".shipnotes.yml": "routing:\n  - name: deps\n    actions: [skip]\n"})

	_, err := Finalize(files, []Override{mustFlag(t, `--routing+=[{"name":"deps","actions":["break"]}]`)})

	problems := gateError(t, err, GateOverrides).Problems
	if len(problems) != 1 || problems[0].Path != "routing[1].name" || problems[0].Source != "flag --routing+=" ||
		!strings.Contains(problems[0].Message, "already names routing[0]") {
		t.Errorf("problems = %+v, want one on routing[1].name from the flag", problems)
	}
}

func TestGate1_RoutingRuleNotAMap(t *testing.T) {
	dir := writeFiles(t, map[string]string{".shipnotes.yml": "routing:\n  - actions: [skip]\n  - skip\n"})

	_, err := LoadFiles(dir)

	problems := gateError(t, err, GatePrimary).Problems
	want := Problem{
		Gate: GatePrimary, Path: "routing[1]", Source: filepath.Join(dir, ".shipnotes.yml"), Line: 3,
		Message: "a routing rule must be a map of conditions and actions",
	}

	if len(problems) != 1 || problems[0] != want {
		t.Errorf("problems = %+v, want only %+v", problems, want)
	}
}

// A key written twice in one map would AND the two values, so the rule could
// never match; yaml.v3 checks this only for struct and map targets.
func TestGate1_RepeatedConditionKey(t *testing.T) {
	tests := map[string]struct {
		rule string
		path string
	}{
		"in a rule":     {"subject: /^feat/\n    subject: /^fix/", "routing[0].subject"},
		"inside an or":  {"or:\n      - {subject: /^feat/, subject: /^fix/}", "routing[0].or[0].subject"},
		"actions twice": {"subject: /^feat/\n    actions: [skip]", "routing[0].actions"},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := LoadFiles(writeFiles(t, map[string]string{
				".shipnotes.yml": "routing:\n  - " + test.rule + "\n    actions: [skip]\n",
			}))

			problems := gateError(t, err, GatePrimary).Problems
			if len(problems) != 1 || problems[0].Path != test.path || !strings.Contains(problems[0].Message, "already") {
				t.Errorf("problems = %+v, want one at %s saying the key is already set", problems, test.path)
			}
		})
	}
}

func TestGate1_UnknownPreprocessor(t *testing.T) {
	_, err := LoadFiles(writeFiles(t, map[string]string{".shipnotes.yml": "preprocessors: [github_links]\n"}))

	problems := gateError(t, err, GatePrimary).Problems
	if len(problems) != 1 || problems[0].Path != "preprocessors[0]" || !strings.Contains(problems[0].Message, "github_links") {
		t.Errorf("problems = %+v, want one on preprocessors[0] naming github_links", problems)
	}
}

func TestGate1_UnknownFailOnCheck(t *testing.T) {
	_, err := LoadFiles(writeFiles(t, map[string]string{".shipnotes.yml": "fail_on: [filter_mismatch]\n"}))

	problems := gateError(t, err, GatePrimary).Problems
	if len(problems) != 1 || problems[0].Path != "fail_on[0]" || !strings.Contains(problems[0].Message, "filter_mismatch") {
		t.Errorf("problems = %+v, want one on fail_on[0] naming filter_mismatch", problems)
	}
}

// fail_on: missing_tickets can only fire with Jira on and a filter query set.
func TestGate3_MissingTicketsCheckNeedsJiraAndFilter(t *testing.T) {
	jira := "jira:\n  enabled: true\n  base_url: https://acme.atlassian.net\n  email: me@acme.com\n  token: secret\n"
	tests := map[string]struct {
		file string
		want string
	}{
		"jira off":  {file: "fail_on: [ungrouped, missing_tickets]\n", want: "needs Jira"},
		"no filter": {file: jira + "fail_on: [missing_tickets]\n", want: "needs jira.filter.jql"},
		"filter":    {file: jira + "  filter:\n    jql: project = FE\nfail_on: [missing_tickets]\n"},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := Finalize(mustLoad(t, map[string]string{".shipnotes.yml": test.file}), nil)
			if test.want == "" {
				if err != nil {
					t.Fatalf("err = %v, want none", err)
				}

				return
			}

			problems := gateError(t, err, GateOverrides).Problems
			if len(problems) != 1 || !strings.HasPrefix(problems[0].Path, "fail_on[") ||
				!strings.Contains(problems[0].Message, test.want) {
				t.Errorf("problems = %+v, want one on fail_on saying %q", problems, test.want)
			}
		})
	}
}

// The Jira templates set an empty JQL and still route ticket_filter_match.
func TestGate3_FilterMatchWithEmptyJQLIsValid(t *testing.T) {
	files := mustLoad(t, map[string]string{".shipnotes.yml": `jira:
  enabled: true
  base_url: https://acme.atlassian.net
  email: me@acme.com
  token: secret
  filter:
    jql: ""
routing:
  - ticket_filter_match: false
    actions: [{add_group: Outside}]
`})

	if _, err := Finalize(files, nil); err != nil {
		t.Errorf("Finalize: %v", err)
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
func TestGate3_TicketConditionWithJiraOffNamesRuleIndex(t *testing.T) {
	files := mustLoad(t, map[string]string{".shipnotes.yml": `routing:
  - subject: /^feat/
    actions: [{add_group: Features}]
  - ticket_status_label: /^done/i
    actions: [{add_group: Done}]
  - not:
      ticket_title: /hotfix/i
    actions: [{add_group: Other}]
  - ticket_filter_match: false
    actions: [skip]
preprocessors: [jira_markdown_links]
`})

	_, err := Finalize(files, nil)

	problems := gateError(t, err, GateOverrides).Problems

	paths := make([]string, 0, len(problems))
	for _, problem := range problems {
		paths = append(paths, problem.Path)
	}

	want := "routing[1].ticket_status_label,routing[2].not.ticket_title,routing[3].ticket_filter_match,preprocessors[0]"
	if got := strings.Join(paths, ","); got != want {
		t.Errorf("paths = %s, want %s", got, want)
	}

	if len(problems) < 1 || problems[0].Line != 4 {
		t.Errorf("problems = %+v, want the first at line 4", problems)
	}
}

// A ticket condition with Jira off passes gates 1 and 2, since an override
// could still turn Jira on, and is reported only at gate 3.
func TestGates_TicketConditionWithJiraOffWaitsForGate3(t *testing.T) {
	files := mustLoad(t, map[string]string{
		".shipnotes.yml":       "routing:\n  - ticket_status_label: /^done/i\n    actions: [{add_group: Done}]\n",
		".shipnotes.local.yml": "jira:\n  enabled: false\n",
	})

	_, err := Finalize(files, nil)

	problems := gateError(t, err, GateOverrides).Problems
	if len(problems) != 1 || problems[0].Path != "routing[0].ticket_status_label" {
		t.Errorf("problems = %+v, want one on routing[0].ticket_status_label", problems)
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
			rules := strings.Repeat("  - actions: [skip]\n", 3)

			_, err := LoadFiles(writeFiles(t, map[string]string{
				".shipnotes.yml": "routing:\n" + rules + "  - or:\n      - subject: '" + test.literal + "'\n    actions: [skip]\n",
			}))

			problems := gateError(t, err, GatePrimary).Problems
			if len(problems) != 1 || problems[0].Path != "routing[3].or[0].subject" ||
				!strings.Contains(problems[0].Message, test.fragment) {
				t.Errorf("problems = %+v, want routing[3].or[0].subject containing %q", problems, test.fragment)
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
		mustFlag(t, `--routing=[{"subjet": "/x/", "actions": ["skip"]}]`),
	})

	problems := gateError(t, err, GateOverrides).Problems
	if len(problems) != 2 ||
		problems[0].Source != "flag --jira.enabled=" || problems[0].Line != 0 ||
		problems[1].Source != "flag --routing=" || problems[1].Path != "routing[0].subjet" {
		t.Errorf("problems = %+v, want a type error from each flag", problems)
	}

	if strings.Contains(err.Error(), "hunter2") {
		t.Errorf("error %q shows the override's value, which may be a secret", err)
	}
}

// Each jira.fields entry records where it was set, so a warning about it can
// point at the file line or the override.
func TestGate3_JiraFieldSourcesNameFileLineAndOverride(t *testing.T) {
	files := mustLoad(t, map[string]string{".shipnotes.yml": "jira:\n  fields:\n    - flagged: Flagged\n"})

	config, err := Finalize(files, []Override{mustFlag(t, `--jira.fields+=[{"team": "customfield_1"}]`)})
	if err != nil {
		t.Fatalf("Finalize: %v", err)
	}

	want := []JiraField{
		{Alias: "flagged", Field: "Flagged", Source: files.Main.Path + ":3"},
		{Alias: "team", Field: "customfield_1", Source: "flag --jira.fields+="},
	}
	if !slices.Equal(config.Jira.Fields, want) {
		t.Errorf("jira.fields = %+v, want %+v", config.Jira.Fields, want)
	}
}

func TestGate1_JiraFieldShape(t *testing.T) {
	_, err := LoadFiles(writeFiles(t, map[string]string{".shipnotes.yml": "jira:\n  fields: [flagged]\n"}))

	if err == nil || !strings.Contains(err.Error(), "a Jira field must be one `alias: field` entry") {
		t.Errorf("err = %v, want the jira.fields shape problem", err)
	}
}

func TestGate1_ReportsEveryProblemTogether(t *testing.T) {
	_, err := LoadFiles(writeFiles(t, map[string]string{".shipnotes.yml": `jira:
  filter:
    jql: x
routing:
  - subject: /(/
    actions: []
  - actions: [{add_group: ""}]
  - actions: [{tag: ok}, {tag: "<b>"}, {tag: ""}, {tag: UI}, {tag: -x}]
  - actions: [{fail: ok}, {fail: ""}]
`}))

	problems := gateError(t, err, GatePrimary).Problems

	paths := make([]string, 0, len(problems))
	for _, problem := range problems {
		paths = append(paths, problem.Path)
	}

	want := "routing[0].subject,routing[0].actions,routing[1].actions[0],routing[2].actions[1],routing[2].actions[2]," +
		"routing[2].actions[3],routing[2].actions[4],routing[3].actions[1]"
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
	root := parseRoot(t, "routing:\n  - or: [{subject: /a/}, {subject: /b/}]\n")

	if node := nodeAt(root, "routing[0].or[1].subject"); node == nil || node.Value != "/b/" {
		t.Errorf("nodeAt = %+v, want /b/", node)
	}

	for _, path := range []string{"routing[1]", "git.remote", "routing[x]", "routing.subject"} {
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

func TestGate3_JiraLinksPreprocessorNeedsJira(t *testing.T) {
	files := mustLoad(t, map[string]string{".shipnotes.yml": "preprocessors: [jira_markdown_links]\n"})

	_, err := Finalize(files, nil)

	problems := gateError(t, err, GateOverrides).Problems
	if len(problems) != 1 || problems[0].Path != "preprocessors[0]" {
		t.Errorf("problems = %+v, want one on preprocessors[0]", problems)
	}
}
