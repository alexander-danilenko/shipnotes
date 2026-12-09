package jira

// searchResponse is the slice of Jira's response we care about. The /search/jql
// endpoint paginates with an opaque nextPageToken (it ignores the older startAt
// parameter), so that token is how we know whether more pages remain.
type searchResponse struct {
	Issues        []apiIssue `json:"issues"`
	NextPageToken string     `json:"nextPageToken"`
}
