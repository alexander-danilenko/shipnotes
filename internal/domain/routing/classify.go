package routing

import "slices"

// Result is what the rules decided for one commit.
type Result struct {
	// Groups are the groups the commit joined, in the order the rules added
	// them, without duplicates. Empty when no rule added a group.
	Groups []string
	// Skipped is true when a rule removed the commit from the notes; Groups is
	// then empty.
	Skipped bool
}

// Classify runs the rules over one commit, in order. Every rule whose
// condition holds runs its actions: AddGroup collects a group, Break stops
// the rules after this one, and Skip drops the commit and stops at once.
func Classify(rules []Rule, commit Commit) Result {
	var groups []string

	for _, rule := range rules {
		if !rule.matches(commit) {
			continue
		}

		stop := false

		for _, action := range rule.Actions {
			switch action.Kind {
			case Skip:
				return Result{Skipped: true}
			case Break:
				stop = true
			case AddGroup:
				if !slices.Contains(groups, action.Group) {
					groups = append(groups, action.Group)
				}
			}
		}

		if stop {
			break
		}
	}

	return Result{Groups: groups}
}
