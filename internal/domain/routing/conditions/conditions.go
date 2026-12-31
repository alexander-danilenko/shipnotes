package conditions

import (
	"regexp"
	"slices"

	"github.com/alexander-danilenko/shipnotes/internal/domain/routing"
)

// Subject matches the first line of the commit message.
var Subject = Definition{
	Key:         "subject",
	Value:       Regex,
	Description: "The first line of the commit message matches the regex.",
	Regex: func(re *regexp.Regexp) routing.Condition {
		return holdsFunc(func(commit routing.Commit) bool { return re.MatchString(commit.Subject) })
	},
}

// Body matches the whole commit message.
var Body = Definition{
	Key:         "body",
	Value:       Regex,
	Description: "The whole commit message matches the regex; use the m flag to anchor ^ and $ at each line.",
	Regex: func(re *regexp.Regexp) routing.Condition {
		return holdsFunc(func(commit routing.Commit) bool { return re.MatchString(commit.Body) })
	},
}

// AlreadyShipped compares the commit's already-shipped flag.
var AlreadyShipped = Definition{
	Key:   "already_shipped",
	Value: Bool,
	Description: "true: the change already shipped in an earlier release (a cherry-pick copy is on the shipped ref, " +
		"or another commit in the range carries it); false: it did not.",
	Bool: func(want bool) routing.Condition {
		return holdsFunc(func(commit routing.Commit) bool { return commit.AlreadyShipped == want })
	},
}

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

// holdsFunc turns a plain function into a routing.Condition.
type holdsFunc func(commit routing.Commit) bool

func (f holdsFunc) Holds(commit routing.Commit) bool {
	return f(commit)
}

// anyTicket holds when the test holds for at least one of the commit's
// tickets, so a commit without tickets never matches.
func anyTicket(test func(ticket routing.Ticket) bool) holdsFunc {
	return func(commit routing.Commit) bool {
		return slices.ContainsFunc(commit.Tickets, test)
	}
}

// anyTicketMatches holds when the regex matches one ticket field on at least
// one ticket. An empty field (a value Jira did not return) never matches, so
// a regex that matches empty text does not catch tickets with no data.
func anyTicketMatches(re *regexp.Regexp, field func(ticket routing.Ticket) string) holdsFunc {
	return anyTicket(func(ticket routing.Ticket) bool {
		text := field(ticket)

		return text != "" && re.MatchString(text)
	})
}
