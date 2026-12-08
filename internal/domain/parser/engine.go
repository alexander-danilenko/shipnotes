package parser

import "slices"

// Input is what the rules can see of one commit.
type Input struct {
	// Subject is the first line of the commit message.
	Subject string
	// Body is the full commit message.
	Body string
	// TicketStatuses holds the status of each ticket the commit carries;
	// it is empty when the commit has no tickets or Jira is off.
	TicketStatuses []string
	// TicketTitles holds the title of each ticket the commit carries;
	// it is empty when the commit has no tickets or Jira is off.
	TicketTitles []string
	// AlreadyShipped is true when git shows the commit's change already went out.
	AlreadyShipped bool
	// TicketFilterMismatch is true when a Jira filter is set and the commit
	// carries at least one ticket the filter did not return.
	TicketFilterMismatch bool
}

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
// conditions all hold runs its actions: AddGroup collects a group, Break stops
// the rules after this one, and Skip drops the commit and stops at once.
func Classify(rules []Rule, in Input) Result {
	var groups []string

	for _, rule := range rules {
		if !rule.matches(in) {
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
