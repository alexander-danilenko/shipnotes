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

// Action is one step a matching rule takes.
type Action struct {
	// Kind is what the action does.
	Kind ActionKind
	// Group is the group name, used only by AddGroup.
	Group string
	// Tag is the label name, used only by Tag.
	Tag string
	// Reason is the gate failure's reason, used only by Fail.
	Reason string
}

// ActionKind names what an Action does. Its value is the action's config
// spelling, which is also how the JSON output names it.
type ActionKind string

const (
	// AddGroup adds the commit to the group named in Action.Group.
	AddGroup ActionKind = "add_group"
	// Skip removes the commit from the release notes and stops later rules.
	Skip ActionKind = "skip"
	// Break stops later rules for this commit; the current rule's remaining
	// actions still run.
	Break ActionKind = "break"
	// Tag adds the label named in Action.Tag to the commit.
	Tag ActionKind = "tag"
	// Fail records the gate failure named in Action.Reason for the commit.
	// Like AddGroup it does not stop the rules.
	Fail ActionKind = "fail"
)
