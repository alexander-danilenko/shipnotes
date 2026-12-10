package routing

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
