package routing

import "slices"

// Classify runs the rules over one commit, in order. Every rule whose
// condition holds runs its actions: AddGroup collects a group, Break stops
// the rules after this one, Tag collects a label, Fail collects a gate failure
// reason, and Skip drops the commit and stops at once, keeping the failures
// already collected.
// Each matching rule leaves a Step saying what it did.
func Classify(rules []Rule, commit Commit) Result {
	var groups, tags, failures []string

	steps := []Step{}

	for _, rule := range rules {
		if !rule.matches(commit) {
			continue
		}

		step := Step{RuleID: rule.ID, AddedGroups: []string{}, AddedTags: []string{}, AddedFailures: []string{}}

		for _, action := range rule.Actions {
			switch action.Kind {
			case Skip:
				step.Stopped = true

				return Result{Skipped: true, Failures: failures, Steps: append(steps, step)}
			case Break:
				step.Stopped = true
			case AddGroup:
				if !slices.Contains(groups, action.Group) {
					groups = append(groups, action.Group)
					step.AddedGroups = append(step.AddedGroups, action.Group)
				}
			case Tag:
				if !slices.Contains(tags, action.Tag) {
					tags = append(tags, action.Tag)
					step.AddedTags = append(step.AddedTags, action.Tag)
				}
			case Fail:
				if !slices.Contains(failures, action.Reason) {
					failures = append(failures, action.Reason)
					step.AddedFailures = append(step.AddedFailures, action.Reason)
				}
			}
		}

		steps = append(steps, step)

		if step.Stopped {
			break
		}
	}

	return Result{Groups: groups, Tags: tags, Failures: failures, Steps: steps}
}
