package routing

// Ticket is what the routing rules can see of one ticket a commit carries.
// A field Jira did not return is empty.
type Ticket struct {
	// Status is the ticket's status label, such as "In Review".
	Status string
	// Title is the ticket's summary.
	Title string
	// ProjectKey is the ticket's project key, such as "FE".
	ProjectKey string
	// ProjectName is the project's display name, such as "Consumer".
	ProjectName string
	// InFilter is true when jira.filter.jql returned the ticket. With no JQL
	// set, every ticket counts as returned.
	InFilter bool
}
