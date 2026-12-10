package application

// Input is everything the use case needs from the caller.
type Input struct {
	CommitHash string
	// OutputPath is where to write, passed to the Writer as is: the cli has
	// already resolved it (a relative path placed inside the repository
	// directory, or "-" for standard output). It must not be empty.
	OutputPath string
	// JQL is the optional jira.filter.jql query that selects the release's
	// tickets, passed as configured. When empty, or when the Service has no
	// searcher (Jira off), no filter applies and every ticket in the commit
	// range is kept.
	JQL string
}
