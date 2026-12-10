package config

// ActionKind names what a routing action does.
type ActionKind string

// The routing actions. AddGroup carries a group name, Tag a tag name and Fail
// a reason; Skip and Break are bare words.
const (
	ActionAddGroup ActionKind = "add_group"
	ActionSkip     ActionKind = "skip"
	ActionBreak    ActionKind = "break"
	ActionTag      ActionKind = "tag"
	ActionFail     ActionKind = "fail"
)
