package routing

// Not holds when its condition does not.
type Not struct {
	// Of is the negated condition.
	Of Condition
}

// Holds implements Condition.
func (not Not) Holds(commit Commit) bool {
	return !not.Of.Holds(commit)
}
