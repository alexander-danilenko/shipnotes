package routing

// Rule is one routing rule: a condition and the actions to run when it holds.
type Rule struct {
	// ID names the rule in the output: its Name when set, otherwise its place in
	// the config, "routing[<0-based index>]". The config computes it, so the
	// domain never formats it.
	ID string
	// Name is the rule's optional configured name; "" when unset.
	Name string
	// When is the rule's condition. A nil When matches every commit, which
	// makes the rule a catch-all.
	When Condition
	// Actions run in order when the condition holds.
	Actions []Action
}

func (r Rule) matches(commit Commit) bool {
	return r.When == nil || r.When.Holds(commit)
}
