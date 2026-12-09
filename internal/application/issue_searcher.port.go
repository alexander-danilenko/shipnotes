package application

import (
	"context"
)

// IssueSearcher resolves a JQL query into the keys of the issues it matches,
// used only when the config sets jira.filter.jql. The Jira client implements it. Keeping
// it behind a port lets the use case turn the query into the release issue list
// without the application layer depending on the Jira adapter.
type IssueSearcher interface {
	SearchByJQL(ctx context.Context, jql string) ([]string, error)
}
