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
	// Tag adds the label named in Action.Tag to the commit.
	Tag
)

// String returns the action's config spelling, which is also how the JSON
// output names it: "add_group", "skip", "break" or "tag".
func (k ActionKind) String() string {
	switch k {
	case AddGroup:
		return "add_group"
	case Skip:
		return "skip"
	case Break:
		return "break"
	case Tag:
		return "tag"
	}

	return ""
}
