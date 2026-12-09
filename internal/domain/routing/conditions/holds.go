package conditions

import (
	"regexp"
	"slices"

	"github.com/alexander-danilenko/shipnotes/internal/domain/routing"
)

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
