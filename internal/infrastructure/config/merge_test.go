package config

import (
	"reflect"
	"testing"

	"github.com/alexander-danilenko/shipnotes/internal/domain/routing"
)

func TestLoadFiles_LocalScalarOverridesKeyByKey(t *testing.T) {
	dir := writeFiles(t, map[string]string{
		".shipnotes.yml":       "jira:\n  base_url: https://acme.atlassian.net\n  filter:\n    jql: project = A\n",
		".shipnotes.local.yml": "jira:\n  filter:\n    jql: project = B\n",
	})

	files, err := loadFiles(dir)
	if err != nil {
		t.Fatalf("loadFiles: %v", err)
	}

	want := Jira{
		BaseURL:            "https://acme.atlassian.net",
		CommitSubjectRegex: defaultSubjectRegex,
		Filter:             Filter{JQL: "project = B"},
	}
	if !reflect.DeepEqual(files.Config.Jira, want) {
		t.Errorf("jira = %+v, want %+v", files.Config.Jira, want)
	}
}

func TestLoadFiles_LocalArrayReplacesWhole(t *testing.T) {
	dir := writeFiles(t, map[string]string{
		".shipnotes.yml": "git:\n  remote: origin\nrouting:\n" +
			"  - subject: /^feat/\n    actions: [{add_group: Features}]\n" +
			"  - subject: /^fix/\n    actions: [{add_group: Fixes}]\n",
		".shipnotes.local.yml": "routing:\n  - subject: /^chore/\n    actions: [skip]\n",
	})

	files, err := loadFiles(dir)
	if err != nil {
		t.Fatalf("loadFiles: %v", err)
	}

	rules := files.Config.Routing
	if len(rules) != 1 || !reflect.DeepEqual(rules[0].Actions, []routing.Action{{Kind: routing.Skip}}) {
		t.Fatalf("routing = %+v, want only the local file's skip rule", rules)
	}

	if !rules[0].When.Holds(routing.Commit{Subject: "chore: x"}) || rules[0].When.Holds(routing.Commit{Subject: "feat: x"}) {
		t.Errorf("the rule should hold for the local file's chore subject only")
	}

	if files.Config.Git.Remote != "origin" {
		t.Errorf("git.remote = %q, want origin from the main file", files.Config.Git.Remote)
	}
}

// A section key whose children are all commented out reads as null; it sets no
// keys, so the default config's values under it survive.
func TestLoadFiles_EmptySectionKeepsTheDefaults(t *testing.T) {
	dir := writeFiles(t, map[string]string{
		".shipnotes.yml": "markdown:\n  # template: |\njira:\n  # enabled: true\n",
	})

	files, err := loadFiles(dir)
	if err != nil {
		t.Fatalf("loadFiles: %v", err)
	}

	if files.Config.Markdown.Template == "" {
		t.Error("markdown.template is empty, want the built-in template")
	}

	if got := files.Config.Jira.CommitSubjectRegex; got != defaultSubjectRegex {
		t.Errorf("commit_subject_regex = %q, want the default", got)
	}
}

func TestMergeNodes_KeepsLineNumbersAndInputs(t *testing.T) {
	dir := writeFiles(t, map[string]string{
		".shipnotes.yml":       "github:\n  repo: a/b\ngit:\n  remote: origin\n",
		".shipnotes.local.yml": "\n\ngit:\n  remote: upstream\n",
	})

	files, err := loadFiles(dir)
	if err != nil {
		t.Fatalf("loadFiles: %v", err)
	}

	// git.remote comes from the local file, at its line 4; github.repo from the main file, at line 2.
	git := files.Merged.Content[mapValueIndex(files.Merged, "git")]
	if remote := git.Content[mapValueIndex(git, "remote")]; remote.Value != "upstream" || remote.Line != 4 {
		t.Errorf("git.remote = %q at line %d, want upstream at line 4", remote.Value, remote.Line)
	}

	github := files.Merged.Content[mapValueIndex(files.Merged, "github")]
	if repo := github.Content[mapValueIndex(github, "repo")]; repo.Line != 2 {
		t.Errorf("github.repo line = %d, want 2", repo.Line)
	}

	// The main file's own tree is unchanged by the merge.
	mainGit := files.Main.Root.Content[mapValueIndex(files.Main.Root, "git")]
	if remote := mainGit.Content[mapValueIndex(mainGit, "remote")]; remote.Value != "origin" {
		t.Errorf("main git.remote = %q after merge, want origin", remote.Value)
	}
}
