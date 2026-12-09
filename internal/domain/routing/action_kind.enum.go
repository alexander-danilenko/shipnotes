package routing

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
