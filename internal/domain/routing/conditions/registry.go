// Package conditions holds every leaf condition a routing rule can use, and the
// Registry that lists them. To add a condition, add one Definition and one line
// to Registry: the config's rule walk reads its key, value kind and Jira need
// from there, and builds it from there.
package conditions

import (
	"regexp"

	"github.com/alexander-danilenko/shipnotes/internal/domain/routing"
)

// Registry lists every condition a routing rule can use, in the order the
// docs present them.
var Registry = []Definition{
	Subject,
	Body,
	AlreadyShipped,
	TicketFilterMatch,
	TicketStatusLabel,
	TicketTitle,
	TicketProjectCode,
	TicketProjectName,
}

// Lookup returns the condition registered under key.
func Lookup(key string) (Definition, bool) {
	for _, definition := range Registry {
		if definition.Key == key {
			return definition, true
		}
	}

	return Definition{}, false
}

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

// ValueKind is the type of value a condition takes in the config.
type ValueKind int

const (
	// Regex is one regex written /pattern/flags.
	Regex ValueKind = iota + 1
	// Bool is true or false.
	Bool
)
