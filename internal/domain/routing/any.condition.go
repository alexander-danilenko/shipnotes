package routing

// Any holds when at least one condition in it holds. It stops at the first
// condition that holds, so the rest are not evaluated.
type Any []Condition

// Holds implements Condition.
func (anyOf Any) Holds(commit Commit) bool {
	for _, condition := range anyOf {
		if condition.Holds(commit) {
			return true
		}
	}

	return false
}
