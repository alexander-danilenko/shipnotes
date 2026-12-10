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

// With Jira off the provider and the searcher must both be untyped nils: the
// builder and the use case read any non-nil interface, even one holding a nil
// *jira.Client, as "Jira on", and would then call the Jira API.
func TestProvideIssueClientIsUntypedNilWhenJiraIsOff(t *testing.T) {
	t.Parallel()

	provider, searcher, _ := provideIssueClient(config.Config{}, terminal.New(io.Discard))
	if provider != nil || searcher != nil {
		t.Errorf("provideIssueClient(Jira off) = %#v, %#v, want two untyped nils", provider, searcher)
	}
}

// With Jira on, the jira.fields entries reach the client in config order, and
// the aliases it keeps (an alias a template cannot use is skipped) are the ones
// every ticket carries.
func TestProvideIssueClientPassesJiraFieldsInConfigOrder(t *testing.T) {
	t.Parallel()

	cfg := config.Config{Jira: config.Jira{Enabled: true, BaseURL: "https://acme.atlassian.net", Fields: []config.JiraField{
		{Alias: "team", Field: "customfield_1", Source: ".shipnotes.yml:3"},
		{Alias: "Bad-Alias", Field: "labels", Source: ".shipnotes.yml:4"},
		{Alias: "flagged", Field: "Flagged", Source: ".shipnotes.yml:5"},
	}}}

	provider, searcher, aliases := provideIssueClient(cfg, terminal.New(io.Discard))
	if provider == nil || searcher == nil {
		t.Fatalf("provideIssueClient(Jira on) = %#v, %#v, want the Jira client", provider, searcher)
	}

	if want := []string{"team", "flagged"}; !slices.Equal(aliases, want) {
		t.Errorf("aliases = %q, want %q", aliases, want)
	}
}
