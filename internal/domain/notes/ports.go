package notes

import (
	"context"
)

// GithubIndex is the port that tells which pull requests and commits exist on
// GitHub, so the builder links only to pages that exist. The git adapter
// implements it with plain git commands; tests supply a fake. It is used only
// when the github_markdown_links preprocessor is on.
type GithubIndex interface {
	// PullRequests returns the number of every pull request the GitHub
	// repository publishes (open, closed or merged).
	PullRequests(ctx context.Context) (map[int]bool, error)
	// Commits maps each of the given short hashes that names a commit on the
	// GitHub repository to that commit's full 40-character hash. A hash that
	// names no such commit is left out of the map.
	Commits(ctx context.Context, shortHashes []string) (map[string]string, error)
}

// Renderer is the port for turning the shipnotes model into its final text
// form. The domain defines the contract; the markdown adapter in the
// infrastructure layer implements it with minijinja. Keeping it behind a
// port means the orchestration layer depends on the idea of "render", not on a
// specific template engine.
type Renderer interface {
	Render(data ReleaseNotes) (string, error)
}
