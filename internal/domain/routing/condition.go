package routing

// Condition is one test a routing rule applies to a commit. Each leaf
// condition (subject, body, a ticket field, ...) lives in the conditions
// package; All, Any and Not below combine them.
type Condition interface {
	// Holds reports whether the condition is true for the commit.
	Holds(commit Commit) bool
}

// Commit is what the routing rules can see of one commit.
type Commit struct {
	// Subject is the first line of the commit message.
	Subject string
	// Body is the full commit message.
	Body string
	// AlreadyShipped is true when git shows the commit's change already went out.
	AlreadyShipped bool
	// Tickets holds one entry per ticket the commit carries; it is empty when
	// the commit has no tickets or Jira is off.
	Tickets []Ticket
}

// Ticket is what the routing rules can see of one ticket a commit carries.
// A field Jira did not return is empty.
type Ticket struct {
	// Status is the ticket's status label, such as "In Review".
	Status string
	// Title is the ticket's summary.
	Title string
	// ProjectKey is the ticket's project key, such as "FE".
	ProjectKey string
	// ProjectName is the project's display name, such as "Consumer".
	ProjectName string
	// InFilter is true when jira.filter.jql returned the ticket. With no JQL
	// set, every ticket counts as returned.
	InFilter bool
}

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

// Not holds when its condition does not.
type Not struct {
	// Of is the negated condition.
	Of Condition
}

// Holds implements Condition.
func (not Not) Holds(commit Commit) bool {
	return !not.Of.Holds(commit)
}
