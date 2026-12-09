package config

// ActionKind names what a routing action does.
type ActionKind string

// The routing actions. AddGroup carries a group name; Skip and Break are bare words.
const (
	ActionAddGroup ActionKind = "add_group"
	ActionSkip     ActionKind = "skip"
	ActionBreak    ActionKind = "break"
)
