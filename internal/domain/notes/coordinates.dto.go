package notes

// Coordinates are the repository web addresses used to build links in the notes.
// They are a small domain value object so no renderer has to import the
// infrastructure config package; the caller maps its settings onto this.
type Coordinates struct {
	// GithubBaseURL is the repository's web base, e.g. https://github.com/acme/widgets.
	GithubBaseURL string
	// JiraBaseURL is the Jira site base, e.g. https://acme.atlassian.net.
	JiraBaseURL string
}
