package jira

// apiIssue is a single issue as Jira's API v3 returns it. The JSON tags match
// the API; any fields we do not list are ignored when decoding.
type apiIssue struct {
	Key    string    `json:"key"`
	ID     string    `json:"id"`
	Fields apiFields `json:"fields"`
}
