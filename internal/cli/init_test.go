package cli

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/alexander-danilenko/shipnotes/internal/domain/routing"
	"github.com/alexander-danilenko/shipnotes/internal/infrastructure/config"
	"github.com/alexander-danilenko/shipnotes/templates"
)

// Covers AE8: the second init fails and leaves the first file as it was.
func TestInitRefusesToOverwrite(t *testing.T) {
	dir := t.TempDir()

	if code := Run([]string{"init", "conventional", "--repo-dir", dir}, "1.2.3", io.Discard, io.Discard); code != 0 {
		t.Fatalf("first init exit code = %d, want 0", code)
	}

	path := filepath.Join(dir, ".shipnotes.yml")

	first, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(string(first), "/v1.2.3/schema/shipnotes.schema.json") {
		t.Errorf("the $schema line does not name the release:\n%s", first)
	}

	if err := os.WriteFile(path, []byte("groups: []\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	if code := Run([]string{"init", "conventional", "--repo-dir", dir}, "1.2.3", io.Discard, io.Discard); code == 0 {
		t.Fatal("second init exit code = 0, want a failure")
	}

	if second, _ := os.ReadFile(path); string(second) != "groups: []\n" {
		t.Errorf("second init changed the file:\n%s", second)
	}
}

func TestInitRefusesWhenYamlSpellingExists(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ".shipnotes.yaml"), nil, 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := writeStarterConfig(dir, "conventional", "1.0.0"); err == nil {
		t.Fatal("expected init to refuse next to an existing .shipnotes.yaml")
	}

	if _, err := os.Stat(filepath.Join(dir, ".shipnotes.yml")); err == nil {
		t.Error("init wrote .shipnotes.yml beside .shipnotes.yaml")
	}
}

// The default config is every run's lowest layer, not a template init writes,
// and init does not offer it.
func TestInitRefusesTheDefaultConfig(t *testing.T) {
	dir := t.TempDir()

	_, err := writeStarterConfig(dir, templates.DefaultName, "1.0.0")
	if err == nil || strings.Contains(err.Error(), "expected one of default") || strings.Contains(err.Error(), ", default") {
		t.Fatalf("err = %v, want a refusal that does not offer default", err)
	}

	if _, err := os.Stat(filepath.Join(dir, ".shipnotes.yml")); err == nil {
		t.Error("init wrote the default config")
	}

	if slices.Contains(templates.Names(), templates.DefaultName) {
		t.Errorf("Names() = %v, want no %q", templates.Names(), templates.DefaultName)
	}
}

func TestInitRefusesUnknownTemplate(t *testing.T) {
	dir := t.TempDir()

	_, err := writeStarterConfig(dir, "nope", "1.0.0")
	if err == nil || !strings.Contains(err.Error(), "jira_simple") {
		t.Fatalf("err = %v, want one listing the templates", err)
	}

	if _, err := os.Stat(filepath.Join(dir, ".shipnotes.yml")); err == nil {
		t.Error("init wrote a config for an unknown template")
	}
}

// Every template passes all three gates once the Jira credentials it leaves
// to the environment are set, and pins $schema to the release.
func TestEveryTemplateIsValid(t *testing.T) {
	credentials := config.EnvOverrides(func(name string) (string, bool) {
		values := map[string]string{"SHIPNOTES_JIRA_EMAIL": "me@acme.com", "SHIPNOTES_JIRA_TOKEN": "t"}
		value, ok := values[name]

		return value, ok
	})

	for _, name := range templates.Names() {
		t.Run(name, func(t *testing.T) {
			cfg := loadTemplate(t, name, credentials)

			if _, err := builderSettings(cfg); err != nil {
				t.Fatal(err)
			}
		})
	}
}

// loadTemplate writes the named template and runs it through all three gates.
func loadTemplate(t *testing.T, name string, overrides []config.Override) config.Config {
	t.Helper()

	dir := t.TempDir()

	path, err := writeStarterConfig(dir, name, "1.2.3")
	if err != nil {
		t.Fatal(err)
	}

	if text, _ := os.ReadFile(path); !strings.Contains(string(text), "/shipnotes/v1.2.3/schema/shipnotes.schema.json") {
		t.Errorf("the $schema line does not name the release:\n%s", text)
	}

	files, err := config.LoadFiles(dir)
	if err != nil {
		t.Fatalf("gates 1-2: %v", err)
	}

	cfg, err := config.Finalize(files, overrides)
	if err != nil {
		t.Fatalf("gate 3: %v", err)
	}

	return cfg
}

// The conventional and jira_conventional templates sort conventional commits
// into the expected groups.
func TestConventionalTemplatesGroupConventionalCommits(t *testing.T) {
	tests := []struct {
		subject, body string
		want          []string
		skipped       bool
	}{
		{subject: "feat: add login", want: []string{"Features"}},
		{subject: "fix(api): handle nil", want: []string{"Fixes"}},
		{subject: "feat!: drop v1 flags", want: []string{"Breaking Changes", "Features"}},
		{subject: "refactor: split cli", body: "refactor: split cli\n\nBREAKING CHANGE: new API", want: []string{"Breaking Changes", "Refactoring"}},
		{subject: "ci: cache modules", want: []string{"Chores"}},
		{subject: `Revert "feat: add login"`, want: []string{"Reverts"}},
		{subject: "Merge pull request #1 from x/y", skipped: true},
		{subject: "update readme"},
	}

	settings, err := builderSettings(loadTemplate(t, "conventional", nil))
	if err != nil {
		t.Fatal(err)
	}

	if settings.TicketSubject != nil {
		t.Error("the conventional template should leave Jira off")
	}

	// The template names no rule, so each keeps the id of its place in the list.
	for i, rule := range settings.Rules {
		if want := fmt.Sprintf("routing[%d]", i); rule.ID != want {
			t.Errorf("rule %d: ID = %q, want %q", i, rule.ID, want)
		}
	}

	for _, tc := range tests {
		got := routing.Classify(settings.Rules, routing.Commit{Subject: tc.subject, Body: tc.body})
		if got.Skipped != tc.skipped || !slices.Equal(got.Groups, tc.want) {
			t.Errorf("%q: got %+v, want groups %v skipped %v", tc.subject, got, tc.want, tc.skipped)
		}
	}
}

// The Jira templates find the ticket key where their commits put it.
func TestJiraTemplatesFindTicketKeys(t *testing.T) {
	credentials := config.EnvOverrides(func(name string) (string, bool) {
		return "me@acme.com", name == "SHIPNOTES_JIRA_EMAIL" || name == "SHIPNOTES_JIRA_TOKEN"
	})

	tests := []struct{ template, subject, want string }{
		{"jira_simple", "PROJ-123 Fix the login page", "PROJ-123"},
		{"jira_simple", "Fix PROJ-123", ""},
		{"jira_conventional", "feat(PROJ-123): add login", "PROJ-123"},
		{"jira_conventional", "fix: PROJ-7 nil check", "PROJ-7"},
		{"jira_conventional", "fix: utf-8 encoding", ""},
	}

	for _, tc := range tests {
		settings, err := builderSettings(loadTemplate(t, tc.template, credentials))
		if err != nil {
			t.Fatal(err)
		}

		match := settings.TicketSubject.FindStringSubmatch(tc.subject)

		got := ""
		if match != nil {
			got = match[len(match)-1]
		}

		if got != tc.want {
			t.Errorf("%s %q: key %q, want %q", tc.template, tc.subject, got, tc.want)
		}
	}
}

// A rule read from YAML combines and + not, as the revert example does, and
// its add_group and tag actions both reach the domain rule.
func TestRoutingRuleFromYAML(t *testing.T) {
	dir := t.TempDir()

	rules := "routing:\n  - and:\n      - subject: /^revert\\b/i\n      - not: {subject: /^reapply\\b/i}\n" +
		"    actions: [{add_group: Reverted}, {tag: revert}]\n"
	if err := os.WriteFile(filepath.Join(dir, ".shipnotes.yml"), []byte(rules), 0o600); err != nil {
		t.Fatal(err)
	}

	files, err := config.LoadFiles(dir)
	if err != nil {
		t.Fatal(err)
	}

	cfg, err := config.Finalize(files, nil)
	if err != nil {
		t.Fatal(err)
	}

	settings, err := builderSettings(cfg)
	if err != nil {
		t.Fatal(err)
	}

	for subject, want := range map[string][]string{"revert: x": {"Reverted"}, "reapply: revert x": nil} {
		if got := routing.Classify(settings.Rules, routing.Commit{Subject: subject}); !slices.Equal(got.Groups, want) {
			t.Errorf("%q: groups %v, want %v", subject, got.Groups, want)
		}
	}

	if got := routing.Classify(settings.Rules, routing.Commit{Subject: "revert: x"}).Tags; !slices.Equal(got, []string{"revert"}) {
		t.Errorf("tags = %v, want [revert]", got)
	}
}

// A dev build has no release tag to pin, so init keeps the $schema on master.
func TestInitKeepsMasterSchemaForDevBuilds(t *testing.T) {
	t.Parallel()

	path, err := writeStarterConfig(t.TempDir(), "conventional", "dev")
	if err != nil {
		t.Fatal(err)
	}

	if text, _ := os.ReadFile(path); !strings.Contains(string(text), "/shipnotes/master/schema/shipnotes.schema.json") {
		t.Errorf("the $schema line does not name master:\n%s", text)
	}
}
