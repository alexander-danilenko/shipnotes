// Package routing runs the routing rules from the config: an ordered list of
// rules, each a tree of conditions plus the actions to take when it holds. It
// decides which groups one commit joins, which tags it carries and which gate
// failures it records, or that the commit is dropped. It is pure domain logic
// with no I/O: the config layer reads the rule tree, the cli builds Rule values
// from it, and the notes builder feeds each commit in.
//
// All, Any and Not combine conditions. Every leaf condition is in the
// conditions package.
package routing

import (
	"slices"
)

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

// Step records what one matching rule did to one commit.
type Step struct {
	// RuleID is the ID of the rule that matched.
	RuleID string
	// AddedGroups are the groups this rule newly added, in order; a group an
	// earlier rule already added is not repeated. Never nil, so a rule that
	// matched but added nothing is written as [].
	AddedGroups []string
	// AddedTags are the tags this rule newly added, in order, like AddedGroups.
	// Never nil.
	AddedTags []string
	// AddedFailures are the gate failure reasons this rule newly recorded, in
	// order, like AddedGroups. Never nil.
	AddedFailures []string
	// Stopped is true when this rule's break or skip ended evaluation.
	Stopped bool
}
