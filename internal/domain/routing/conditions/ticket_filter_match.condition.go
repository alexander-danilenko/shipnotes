package conditions

import "github.com/alexander-danilenko/shipnotes/internal/domain/routing"

// TicketFilterMatch checks whether the commit's tickets were returned by
// jira.filter.jql.
var TicketFilterMatch = Definition{
	Key:       "ticket_filter_match",
	Value:     Bool,
	NeedsJira: true,
	Description: "true: any of the commit's tickets was returned by jira.filter.jql; false: any of them was not. " +
		"With no JQL set, every ticket counts as returned.",
	Bool: func(want bool) routing.Condition {
		return anyTicket(func(ticket routing.Ticket) bool { return ticket.InFilter == want })
	},
}
