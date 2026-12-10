package notes

// GateCheck names the check behind a gate failure. Its values are the JSON
// output's spelling; MissingTickets and Ungrouped are also the values of the
// fail_on config key.
type GateCheck string

const (
	// GateRule: a routing rule's fail action matched the commit.
	GateRule GateCheck = "rule"
	// GateMissingTickets: the Jira filter returned a ticket no commit in the
	// range carries.
	GateMissingTickets GateCheck = "missing_tickets"
	// GateUngrouped: no routing rule put the commit in a group.
	GateUngrouped GateCheck = "ungrouped"
)
