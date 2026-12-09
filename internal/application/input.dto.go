package application

// Input is everything the use case needs from the caller.
type Input struct {
	CommitHash string
	// OutputPath is the file to write; a relative path is placed inside the
	// repository directory. It must not be empty: the caller names the file.
	OutputPath string
	// JQL is the optional jira.filter.jql query that selects the release's
	// tickets, passed as configured. When empty, or when the Service has no
	// searcher (Jira off), no filter applies and every ticket in the commit
	// range is kept.
	JQL string
}
