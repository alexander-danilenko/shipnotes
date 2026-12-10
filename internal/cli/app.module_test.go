package cli

import (
	"io"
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
