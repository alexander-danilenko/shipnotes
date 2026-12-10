package notes

// Run records how the run chose its inputs, so the notes say what they were
// built from: a wrong range or shipped ref is visible in the output instead of
// looking the same as "nothing found".
type Run struct {
	RangeStart RangeStart `json:"range_start"`
	RangeEnd   RangeEnd   `json:"range_end"`
	ShippedRef ShippedRef `json:"shipped_ref"`
	// Remote is the configured git.remote, or "" when unset (the first remote
	// is then used to find the newest release tag).
	Remote string `json:"remote"`
	// JiraFilterJQL is the jira.filter.jql query the run used, or "" when Jira
	// is off or no query is set.
	JiraFilterJQL string `json:"jira_filter_jql"`
}
