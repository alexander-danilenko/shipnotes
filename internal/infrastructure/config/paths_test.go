package config

import "testing"

func TestConfigKeys_EnvNamesAreUnique(t *testing.T) {
	seen := make(map[string]string)

	for path := range configKeys() {
		name := envName(path)
		if other, taken := seen[name]; taken {
			t.Errorf("%s and %s both map to %s", path, other, name)
		}

		seen[name] = path
	}
}

func TestConfigKeys_Kinds(t *testing.T) {
	keys := configKeys()

	tests := map[string]keyKind{
		"groups":                    kindArray,
		"routing":                   kindArray,
		"preprocessors":             kindArray,
		"jira.projects":             kindArray,
		"jira.enabled":              kindScalar,
		"jira.filter.jql":           kindString,
		"jira.commit_subject_regex": kindString,
		"git.last_ref":              kindString,
	}
	for path, want := range tests {
		if got, ok := keys[path]; !ok || got != want {
			t.Errorf("configKeys()[%q] = %v, %v; want %v, true", path, got, ok, want)
		}
	}

	// Structs are not keys of their own: only their fields are.
	for _, path := range []string{"jira", "jira.filter", "git"} {
		if _, ok := keys[path]; ok {
			t.Errorf("configKeys() has %q, want only leaf keys", path)
		}
	}
}

func TestEnvName_KeepsUnderscoresInsideKeys(t *testing.T) {
	overrides := EnvOverrides(lookupIn(map[string]string{"SHIPNOTES_JIRA_COMMIT_SUBJECT_REGEX": "/^x/"}))

	if len(overrides) != 1 || overrides[0].Path != "jira.commit_subject_regex" {
		t.Fatalf("overrides = %+v, want one on jira.commit_subject_regex", overrides)
	}
}
