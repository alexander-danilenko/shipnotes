package routing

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
