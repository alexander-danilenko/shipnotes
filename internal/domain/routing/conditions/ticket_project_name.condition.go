package conditions

import (
	"regexp"

	"github.com/alexander-danilenko/shipnotes/internal/domain/routing"
)

// TicketProjectName matches a field of the commit's tickets.
var TicketProjectName = Definition{
	Key:       "ticket_project_name",
	Value:     Regex,
	NeedsJira: true,
	Description: "Any of the commit's tickets is in a project whose name (jira.projects, then Jira's own name) " +
		"the regex matches.",
	Regex: func(re *regexp.Regexp) routing.Condition {
		return anyTicketMatches(re, func(ticket routing.Ticket) string { return ticket.ProjectName })
	},
}
