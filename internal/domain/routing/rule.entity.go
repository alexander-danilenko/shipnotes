package routing

// Rule is one routing rule: a condition and the actions to run when it holds.
type Rule struct {
	// When is the rule's condition. A nil When matches every commit, which
	// makes the rule a catch-all.
	When Condition
	// Actions run in order when the condition holds.
	Actions []Action
}

func (r Rule) matches(commit Commit) bool {
	return r.When == nil || r.When.Holds(commit)
}
