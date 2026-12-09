package cli

import (
	"testing"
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
