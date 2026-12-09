package routing

// Condition is one test a routing rule applies to a commit. Each leaf
// condition (subject, body, a ticket field, ...) lives in the conditions
// package; All, Any and Not (all/any/not.condition.go) combine them.
type Condition interface {
	// Holds reports whether the condition is true for the commit.
	Holds(commit Commit) bool
}
