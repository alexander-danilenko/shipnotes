package notes

// Ticket is one Jira ticket. Title, status and creation date are empty when
// Jira did not return the ticket (a mistyped key, or no permission to see it).
type Ticket struct {
	Key       string `json:"key"`
	Project   string `json:"project"`
	Title     string `json:"title"`
	Status    string `json:"status"`
	CreatedAt string `json:"created_at"` // RFC 3339, or "" when unknown
	// URL is the ticket's Jira page, or "" when the Jira site is unknown.
	URL string `json:"url"`
	// MatchFilter is true when jira.filter.jql returned the ticket, or when no
	// filter is set; false for a ticket outside the filter's result.
	MatchFilter bool `json:"match_filter"`
	// MissingInRange is true for a ticket the filter returned that no commit in
	// the range carries; such a ticket has no commits.
	MissingInRange bool `json:"missing_in_range"`
	// Commits are the hashes of the ticket's commits, oldest first.
	Commits []string `json:"commits"`
	// Tags are the tags of the ticket's commits, without duplicates, in the
	// order its commits (oldest first) first carry them.
	Tags []string `json:"tags"`
	// Fields are the configured Jira fields (jira.fields), keyed by alias. Every
	// alias in ReleaseNotes.TicketFieldsOrder is present, "" when the field is
	// empty, could not be read, or Jira did not return the ticket.
	Fields map[string]string `json:"fields"`
}
