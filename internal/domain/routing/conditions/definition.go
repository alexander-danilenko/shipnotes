// Package conditions holds every leaf condition a routing rule can use, one
// per file, and the Registry that lists them. To add a condition, add a file
// with one Definition and one line to Registry: the config's rule walk reads
// its key, value kind and Jira need from there, and builds it from there.
package conditions

import (
	"regexp"
	"slices"

	"github.com/alexander-danilenko/shipnotes/internal/domain/routing"
)

// ValueKind is the type of value a condition takes in the config.
type ValueKind int

const (
	// Regex is one regex written /pattern/flags.
	Regex ValueKind = iota + 1
	// Bool is true or false.
	Bool
)

// Definition describes one condition: its config key, what value it takes,
// and how to build it. Exactly one of Regex and Bool is set, matching Value.
type Definition struct {
	// Key is the condition's key in a routing rule, such as "subject".
	Key string
	// Value is the type of value the key takes.
	Value ValueKind
	// NeedsJira is true when the condition reads ticket data, so it is only
	// valid with jira.enabled.
	NeedsJira bool
	// Description is one line for the schema and the docs.
	Description string
	// Regex builds the condition from its compiled regex; set when Value is Regex.
	Regex func(re *regexp.Regexp) routing.Condition
	// Bool builds the condition from its bool; set when Value is Bool.
	Bool func(want bool) routing.Condition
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
