package conditions

import "github.com/alexander-danilenko/shipnotes/internal/domain/routing"

// AlreadyShipped compares the commit's already-shipped flag.
var AlreadyShipped = Definition{
	Key:   "already_shipped",
	Value: Bool,
	Description: "true: the change already shipped in an earlier release (a cherry-pick copy is on the shipped ref, " +
		"or another commit in the range carries it); false: it did not.",
	Bool: func(want bool) routing.Condition {
		return holdsFunc(func(commit routing.Commit) bool { return commit.AlreadyShipped == want })
	},
}
