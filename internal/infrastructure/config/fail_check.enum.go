package config

// FailCheck names one run-wide release gate check listed under fail_on. When
// it finds anything, the run still writes its notes, then exits with code 2.
type FailCheck string

// The fail_on checks.
const (
	// FailOnMissingTickets fails the gate for each ticket the Jira filter
	// returned that no commit in the range carries. It needs Jira and
	// jira.filter.jql.
	FailOnMissingTickets FailCheck = "missing_tickets"
	// FailOnUngrouped fails the gate for each commit no routing rule put in a
	// group.
	FailOnUngrouped FailCheck = "ungrouped"
)
