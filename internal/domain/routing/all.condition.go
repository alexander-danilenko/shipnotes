package routing

// All holds when every condition in it holds. An empty All holds, which is
// what a rule with no conditions needs: it matches every commit.
type All []Condition

// Holds implements Condition.
func (all All) Holds(commit Commit) bool {
	for _, condition := range all {
		if !condition.Holds(commit) {
			return false
		}
	}

	return true
}
