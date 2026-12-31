package cli

import (
	"io"
	"slices"
	"testing"

	"github.com/alexander-danilenko/shipnotes/internal/infrastructure/config"
	"github.com/alexander-danilenko/shipnotes/internal/infrastructure/terminal"
)

// With github_markdown_links off the index must be an untyped nil: the builder
// reads any non-nil interface, even one holding a nil *git.GithubIndex, as
// "links on", and would then ask git about pull requests.
func TestProvideGithubIndexIsUntypedNilWhenLinksAreOff(t *testing.T) {
	t.Parallel()

	if index := provideGithubIndex(t.Context(), false, t.TempDir(), "https://github.com/acme/app"); index != nil {
		t.Errorf("provideGithubIndex(links off) = %#v, want an untyped nil", index)
	}
}

// With Jira off the settings must be nil and the searcher an untyped nil: the
// use case reads any non-nil interface, even one holding a nil *jira.Client, as
// "Jira on", and would then call the Jira API.
func TestProvideJiraIsNilWhenJiraIsOff(t *testing.T) {
	t.Parallel()

	settings, searcher, err := provideJira(config.Config{}, terminal.New(io.Discard))
	if settings != nil || searcher != nil || err != nil {
		t.Errorf("provideJira(Jira off) = %#v, %#v, %v, want nil, an untyped nil and no error", settings, searcher, err)
	}
}

// With Jira on, the jira.fields entries reach the client in config order, and
// the aliases it keeps (an alias a template cannot use is skipped) are the ones
// every ticket carries.
func TestProvideJiraPassesJiraFieldsInConfigOrder(t *testing.T) {
	t.Parallel()

	cfg := config.Config{Jira: config.Jira{
		Enabled: true, BaseURL: "https://acme.atlassian.net", CommitSubjectRegex: "/^[A-Z]+-[0-9]+/",
		Fields: []config.JiraField{
			{Alias: "team", Field: "customfield_1", Source: ".shipnotes.yml:3"},
			{Alias: "Bad-Alias", Field: "labels", Source: ".shipnotes.yml:4"},
			{Alias: "flagged", Field: "Flagged", Source: ".shipnotes.yml:5"},
		},
	}}

	settings, searcher, err := provideJira(cfg, terminal.New(io.Discard))
	if err != nil {
		t.Fatal(err)
	}

	if settings == nil || settings.Issues == nil || searcher == nil {
		t.Fatalf("provideJira(Jira on) = %#v, %#v, want the Jira client in both", settings, searcher)
	}

	if want := []string{"team", "flagged"}; !slices.Equal(settings.TicketFields, want) {
		t.Errorf("aliases = %q, want %q", settings.TicketFields, want)
	}
}
