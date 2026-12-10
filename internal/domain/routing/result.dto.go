package routing

// Result is what the rules decided for one commit.
type Result struct {
	// Groups are the groups the commit joined, in the order the rules added
	// them, without duplicates. Empty when no rule added a group.
	Groups []string
	// Tags are the labels the rules added, in the order they added them,
	// without duplicates. Empty when no rule added a tag.
	Tags []string
	// Failures are the reasons of the gate failures the rules' fail actions
	// recorded, in the order they recorded them, without duplicates. A skip
	// keeps the failures recorded before it.
	Failures []string
	// Skipped is true when a rule removed the commit from the notes; Groups and
	// Tags are then empty.
	Skipped bool
	// Steps has one entry per rule that matched, in rule order, including the
	// rule whose skip ended evaluation. Never nil.
	Steps []Step
}
