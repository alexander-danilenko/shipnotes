// Package conditions holds every leaf condition a routing rule can use, one
// per file, and the Registry that lists them. To add a condition, add a file
// with one Definition and one line to Registry: the config's rule walk reads
// its key, value kind and Jira need from there, and builds it from there.
package conditions

import (
	"regexp"

	"github.com/alexander-danilenko/shipnotes/internal/domain/routing"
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
