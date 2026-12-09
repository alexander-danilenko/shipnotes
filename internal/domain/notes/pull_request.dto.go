package notes

// PullRequest is a pull request a commit's topic refers to.
type PullRequest struct {
	Number int `json:"number"`
	// URL is the pull request's page on GitHub, or "" when the repository is unknown.
	URL string `json:"url"`
}
