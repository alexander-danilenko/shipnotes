package config

import (
	"reflect"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/alexander-danilenko/shipnotes/internal/domain/routing"
)

// lookupIn returns an os.LookupEnv stand-in that reads env.
func lookupIn(env map[string]string) func(string) (string, bool) {
	return func(name string) (string, bool) {
		value, ok := env[name]

		return value, ok
	}
}

// parseRoot parses YAML text into a config tree merged over the default
// config, as LoadFiles would.
func parseRoot(t *testing.T, text string) *yaml.Node {
	t.Helper()

	var document yaml.Node
	if err := yaml.Unmarshal([]byte(text), &document); err != nil {
		t.Fatalf("parse: %v", err)
	}

	return mergeNodes(defaultDocument().Root, document.Content[0])
}

// applyAndDecode applies the env overrides, then the flag arguments, and
// decodes and checks the result, which builds the routing conditions. It
// fails the test on any problem.
func applyAndDecode(t *testing.T, root *yaml.Node, env map[string]string, flags ...string) Config {
	t.Helper()

	overrides := EnvOverrides(lookupIn(env))

	for _, arg := range flags {
		override, ok := FlagOverride(arg)
		if !ok {
			t.Fatalf("FlagOverride(%q) = false, want an override", arg)
		}

		overrides = append(overrides, override)
	}

	final, problems := applyOverrides(root, overrides)
	if len(problems) > 0 {
		t.Fatalf("ApplyOverrides problems: %v", problems)
	}

	config, problems := validateTree(GateFileSystem, final, sources{overrides: overrides})
	if len(problems) > 0 {
		t.Fatalf("validateTree problems: %v", problems)
	}

	return config
}

// Covers AE1.
func TestApplyOverrides_FlagBeatsEnvBeatsFile(t *testing.T) {
	root := parseRoot(t, "jira:\n  filter:\n    jql: A\n")
	env := map[string]string{"SHIPNOTES_JIRA_FILTER_JQL": "B"}

	if got := applyAndDecode(t, root, env, "--jira.filter.jql=C").Jira.Filter; got.JQL != "C" {
		t.Errorf("with flag: filter = %+v, want jql C", got)
	}

	if got := applyAndDecode(t, root, env).Jira.Filter.JQL; got != "B" {
		t.Errorf("without flag: jql = %q, want B", got)
	}
}

// Covers AE2.
func TestApplyOverrides_ArrayOperators(t *testing.T) {
	root := parseRoot(t, "routing:\n"+
		"  - subject: /^feat/\n    actions: [{add_group: Features}]\n"+
		"  - subject: /^fix/\n    actions: [{add_group: Fixes}]\n")
	wip := `[{"subject":"/^wip/i","actions":["skip","break"]}]`

	tests := map[string]struct {
		flag string
		want []string
	}{
		"prepend": {"--routing^=" + wip, []string{"WIP: x", "feat: x", "fix: x"}},
		"append":  {"--routing+=" + wip, []string{"feat: x", "fix: x", "WIP: x"}},
		"replace": {"--routing=" + wip, []string{"WIP: x"}},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			rules := applyAndDecode(t, root, nil, test.flag).Routing

			if len(rules) != len(test.want) {
				t.Fatalf("got %d rules, want %d", len(rules), len(test.want))
			}

			// Rule i holds for the i-th subject and for no other one.
			for i, rule := range rules {
				for j, subject := range test.want {
					if got := rule.When.Holds(routing.Commit{Subject: subject}); got != (i == j) {
						t.Errorf("rule %d holds for %q = %v, want %v", i, subject, got, i == j)
					}
				}
			}
		})
	}

	if got := applyAndDecode(t, root, nil, "--routing^="+wip).Routing[0].Actions; !reflect.DeepEqual(got, []Action{{Kind: ActionSkip}, {Kind: ActionBreak}}) {
		t.Errorf("prepended actions = %+v, want skip, break", got)
	}
}

func TestApplyOverrides_EnvAppendAndPrependOnMissingList(t *testing.T) {
	env := map[string]string{
		"SHIPNOTES_GROUPS__APPEND":  `[{"name":"Last"}]`,
		"SHIPNOTES_GROUPS__PREPEND": `[{"name":"First"}]`,
	}

	got := applyAndDecode(t, parseRoot(t, "git:\n  remote: origin\n"), env).Groups
	if want := []Group{{Name: "First"}, {Name: "Last"}}; !reflect.DeepEqual(got, want) {
		t.Errorf("groups = %+v, want %+v", got, want)
	}
}

func TestApplyOverrides_ProjectsReplaced(t *testing.T) {
	root := parseRoot(t, "jira:\n  projects:\n    - AB: Alpha\n    - CD: Delta\n")

	got := applyAndDecode(t, root, nil, `--jira.projects=[{"FE":"Frontend"}]`).Jira.Projects
	if want := []Project{{Key: "FE", Name: "Frontend"}}; !reflect.DeepEqual(got, want) {
		t.Errorf("projects = %+v, want %+v", got, want)
	}
}

func TestApplyOverrides_ValuesReadByKeyKind(t *testing.T) {
	config := applyAndDecode(t, parseRoot(t, "{}"), nil,
		"--git.last_ref=1234567", "--github.repo=null", "--jira.enabled=true", "--jira.filter.jql=fixVersion = earliestUnreleasedVersion(PROJ)")

	if config.Git.LastRef != "1234567" || config.Github.Repo != "null" || !config.Jira.Enabled ||
		config.Jira.Filter.JQL != "fixVersion = earliestUnreleasedVersion(PROJ)" {
		t.Errorf("config = %+v", config)
	}
}

func TestApplyOverrides_PreprocessorsFlagAppends(t *testing.T) {
	config := applyAndDecode(t, parseRoot(t, "preprocessors: [github_markdown_links]\n"), nil,
		`--preprocessors+=["jira_markdown_links"]`)

	want := []Preprocessor{PreprocessorGithubLinks, PreprocessorJiraLinks}
	if !reflect.DeepEqual(config.Preprocessors, want) {
		t.Errorf("preprocessors = %v, want %v", config.Preprocessors, want)
	}
}

func TestEnvOverrides_PreprocessorsReplaced(t *testing.T) {
	config := applyAndDecode(t, parseRoot(t, "preprocessors: [jira_markdown_links]\n"),
		map[string]string{"SHIPNOTES_PREPROCESSORS": `["github_markdown_links"]`})

	if want := []Preprocessor{PreprocessorGithubLinks}; !reflect.DeepEqual(config.Preprocessors, want) {
		t.Errorf("preprocessors = %v, want %v from the environment", config.Preprocessors, want)
	}
}

// fail_on takes the list overrides: =, += and ^= on a flag, and the env name.
func TestOverrides_FailOn(t *testing.T) {
	root := "fail_on: [ungrouped]\n"
	tests := map[string]struct {
		env  map[string]string
		flag string
		want []FailCheck
	}{
		"flag replaces": {flag: `--fail_on=[]`, want: []FailCheck{}},
		"flag appends":  {flag: `--fail_on+=["missing_tickets"]`, want: []FailCheck{FailOnUngrouped, FailOnMissingTickets}},
		"flag prepends": {flag: `--fail_on^=["missing_tickets"]`, want: []FailCheck{FailOnMissingTickets, FailOnUngrouped}},
		"env replaces":  {env: map[string]string{"SHIPNOTES_FAIL_ON": `["missing_tickets"]`}, want: []FailCheck{FailOnMissingTickets}},
		"env appends":   {env: map[string]string{"SHIPNOTES_FAIL_ON__APPEND": `["missing_tickets"]`}, want: []FailCheck{FailOnUngrouped, FailOnMissingTickets}},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			var flags []string
			if test.flag != "" {
				flags = append(flags, test.flag)
			}

			config := applyAndDecode(t, parseRoot(t, root), test.env, flags...)
			if !reflect.DeepEqual(config.FailOn, test.want) {
				t.Errorf("fail_on = %v, want %v", config.FailOn, test.want)
			}
		})
	}
}

func TestApplyOverrides_Problems(t *testing.T) {
	tests := map[string]struct {
		override Override
		want     Problem
	}{
		"append on a scalar": {
			mustFlag(t, "--git.remote+=upstream"),
			Problem{Source: "flag --git.remote+=", Path: "git.remote", Message: "+= works only on a list key; use = to set this value"},
		},
		"invalid JSON array": {
			Override{Path: "groups", Op: OpReplace, Value: "[{", Source: "env SHIPNOTES_GROUPS"},
			Problem{Source: "env SHIPNOTES_GROUPS", Path: "groups", Message: `want a JSON array, such as ["a", "b"]`},
		},
		"JSON that is not an array": {
			mustFlag(t, `--groups={"name":"x"}`),
			Problem{Source: "flag --groups=", Path: "groups", Message: `want a JSON array, such as ["a", "b"]`},
		},
		"unknown dotted flag": {
			mustFlag(t, "--jira.filter.jqll=x"),
			Problem{Source: "flag --jira.filter.jqll=", Path: "jira.filter.jqll", Message: "not a config key that can be overridden"},
		},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			_, problems := applyOverrides(parseRoot(t, "git:\n  remote: origin\n"), []Override{test.override})
			if !reflect.DeepEqual(problems, []Problem{test.want}) {
				t.Errorf("problems = %+v, want %+v", problems, test.want)
			}
		})
	}
}

func TestApplyOverrides_DoesNotModifyInput(t *testing.T) {
	root := parseRoot(t, "git:\n  remote: origin\nrouting:\n  - subject: /^feat/\n")
	before, _ := yaml.Marshal(root)

	applyOverrides(root, []Override{mustFlag(t, "--git.remote=upstream"), mustFlag(t, `--routing+=[{"subject":"/x/"}]`)})

	if after, _ := yaml.Marshal(root); string(after) != string(before) {
		t.Errorf("root changed:\n%s\nwant:\n%s", after, before)
	}
}

func TestEnvOverrides_IgnoresUnknownNames(t *testing.T) {
	// SHIPNOTES_JIRA_FILTER_GROUP names a removed key, so it is ignored too.
	overrides := EnvOverrides(lookupIn(map[string]string{
		"SHIPNOTES_UNKNOWN_THING": "x", "SHIPNOTES_JIRA_FILTER_GROUP": "Out", "SHIPNOTES_JIRA_FILTER_JQL": "",
	}))

	want := []Override{{Path: "jira.filter.jql", Op: OpReplace, Value: "", Source: "env SHIPNOTES_JIRA_FILTER_JQL"}}
	if !reflect.DeepEqual(overrides, want) {
		t.Errorf("overrides = %+v, want %+v", overrides, want)
	}
}

func TestFlagOverride_Recognizes(t *testing.T) {
	tests := map[string]struct {
		arg  string
		want Override
		ok   bool
	}{
		"dotted":             {"--jira.filter.jql=a=b", Override{Path: "jira.filter.jql", Op: OpReplace, Value: "a=b", Source: "flag --jira.filter.jql="}, true},
		"top-level list":     {"--groups^=[]", Override{Path: "groups", Op: OpPrepend, Value: "[]", Source: "flag --groups^="}, true},
		"cli flag":           {"--format=json", Override{}, false},
		"no value":           {"--jira.filter.jql", Override{}, false},
		"single dash":        {"-jira.filter.jql=x", Override{}, false},
		"positional ref":     {"v1.2.0", Override{}, false},
		"unknown but dotted": {"--a.b=x", Override{Path: "a.b", Op: OpReplace, Value: "x", Source: "flag --a.b="}, true},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			got, ok := FlagOverride(test.arg)
			if ok != test.ok || got != test.want {
				t.Errorf("FlagOverride(%q) = %+v, %v; want %+v, %v", test.arg, got, ok, test.want, test.ok)
			}
		})
	}
}

// mustFlag reads a flag argument that the test expects to be an override.
func mustFlag(t *testing.T, arg string) Override {
	t.Helper()

	override, ok := FlagOverride(arg)
	if !ok {
		t.Fatalf("FlagOverride(%q) = false", arg)
	}

	return override
}
