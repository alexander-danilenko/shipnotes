package conditions

import (
	"regexp"

	"github.com/alexander-danilenko/shipnotes/internal/domain/routing"
)

// TicketTitle matches a field of the commit's tickets.
var TicketTitle = Definition{
	Key:         "ticket_title",
	Value:       Regex,
	NeedsJira:   true,
	Description: "Any of the commit's tickets has a summary the regex matches.",
	Regex: func(re *regexp.Regexp) routing.Condition {
		return anyTicketMatches(re, func(ticket routing.Ticket) string { return ticket.Title })
	},
}
