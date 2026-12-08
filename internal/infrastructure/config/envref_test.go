package config

import (
	"strings"
	"testing"
)

func TestFinalize_ExpandsEnvReferences(t *testing.T) {
	t.Setenv("JIRA_API_TOKEN", "secret")
	t.Setenv("JIRA_USER", "me@acme.com")

	files := mustLoad(t, map[string]string{
		".shipnotes.yml": "jira:\n  enabled: true\n  base_url: https://acme.atlassian.net\n" +
			"  email: $JIRA_USER\n  token: ${JIRA_API_TOKEN}\n" +
			"  filter:\n    jql: project = $NOT_A_REF and x\n    group: Out\n",
	})

	config, err := Finalize(files, nil)
	if err != nil {
		t.Fatal(err)
	}

	if config.Jira.Token != "secret" || config.Jira.Email != "me@acme.com" {
		t.Errorf("token, email = %q, %q, want the env values", config.Jira.Token, config.Jira.Email)
	}

	if want := "project = $NOT_A_REF and x"; config.Jira.Filter.JQL != want {
		t.Errorf("jql = %q, want %q unchanged: only a whole value is a reference", config.Jira.Filter.JQL, want)
	}
}

func TestFinalize_UnsetEnvReferenceNamesKeyAndVariable(t *testing.T) {
	files := mustLoad(t, map[string]string{".shipnotes.yml": "jira:\n  token: ${SHIPNOTES_TEST_UNSET}\n"})

	_, err := Finalize(files, nil)

	problems := gateError(t, err, GateOverrides).Problems
	if len(problems) != 1 || problems[0].Path != "jira.token" || problems[0].Line != 2 ||
		!strings.Contains(problems[0].Message, "$SHIPNOTES_TEST_UNSET") {
		t.Errorf("problems = %+v, want one on jira.token line 2 naming the variable", problems)
	}
}

func TestEnvRefName(t *testing.T) {
	tests := map[string]string{"$A": "A", "${A_1}": "A_1", "$1A": "", "${A": "", "a$A": "", "$A b": "", "/x$/": ""}

	for value, want := range tests {
		name, ok := envRefName(value)
		if name != want || ok != (want != "") {
			t.Errorf("envRefName(%q) = %q, %v, want %q", value, name, ok, want)
		}
	}
}
