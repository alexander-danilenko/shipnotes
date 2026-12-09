package conditions

import (
	"regexp"

	"github.com/alexander-danilenko/shipnotes/internal/domain/routing"
)

// TicketProjectCode matches a field of the commit's tickets.
var TicketProjectCode = Definition{
	Key:         "ticket_project_code",
	Value:       Regex,
	NeedsJira:   true,
	Description: "Any of the commit's tickets is in a project whose key the regex matches, such as /^FE$/.",
	Regex: func(re *regexp.Regexp) routing.Condition {
		return anyTicketMatches(re, func(ticket routing.Ticket) string { return ticket.ProjectKey })
	},
}
