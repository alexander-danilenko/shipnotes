package conditions

import (
	"regexp"

	"github.com/alexander-danilenko/shipnotes/internal/domain/routing"
)

// TicketStatusLabel matches a field of the commit's tickets.
var TicketStatusLabel = Definition{
	Key:         "ticket_status_label",
	Value:       Regex,
	NeedsJira:   true,
	Description: "Any of the commit's tickets has a status label the regex matches, such as /^done$/i.",
	Regex: func(re *regexp.Regexp) routing.Condition {
		return anyTicketMatches(re, func(ticket routing.Ticket) string { return ticket.Status })
	},
}
