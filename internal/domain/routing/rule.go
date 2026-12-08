package routing

// Rule is one routing rule: a condition and the actions to run when it holds.
type Rule struct {
	// When is the rule's condition. A nil When matches every commit, which
	// makes the rule a catch-all.
	When Condition
	// Actions run in order when the condition holds.
	Actions []Action
}

// ActionKind names what an Action does.
type ActionKind int

const (
	// AddGroup adds the commit to the group named in Action.Group.
	AddGroup ActionKind = iota + 1
	// Skip removes the commit from the release notes and stops later rules.
	Skip
	// Break stops later rules for this commit; the current rule's remaining
	// actions still run.
	Break
)

// Action is one step a matching rule takes.
type Action struct {
	// Kind is what the action does.
	Kind ActionKind
	// Group is the group name, used only by AddGroup.
	Group string
}

func (r Rule) matches(commit Commit) bool {
	return r.When == nil || r.When.Holds(commit)
}
