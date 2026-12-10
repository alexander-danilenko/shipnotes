package routing

// Result is what the rules decided for one commit.
type Result struct {
	// Groups are the groups the commit joined, in the order the rules added
	// them, without duplicates. Empty when no rule added a group.
	Groups []string
	// Tags are the labels the rules added, in the order they added them,
	// without duplicates. Empty when no rule added a tag.
	Tags []string
	// Skipped is true when a rule removed the commit from the notes; Groups and
	// Tags are then empty.
	Skipped bool
	// Steps has one entry per rule that matched, in rule order, including the
	// rule whose skip ended evaluation. Never nil.
	Steps []Step
}
