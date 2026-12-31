package notes

// Rule is one configured routing rule and the commits it matched.
type Rule struct {
	// ID is the rule's key in ReleaseNotes.Rules: its name when set, else
	// "routing[<index>]".
	ID string `json:"id"`
	// Name is the rule's configured name, or "" when it has none.
	Name string `json:"name"`
	// Index is the rule's 0-based place in the config's routing list.
	Index   int          `json:"index"`
	Actions []RuleAction `json:"actions"`
	// Commits are the hashes of the kept commits the rule matched, oldest first.
	Commits []string `json:"commits"`
	// SkippedCommits are the hashes of the skipped commits the rule matched,
	// oldest first.
	SkippedCommits []string `json:"skipped_commits"`
}

// RuleAction is one action of a routing rule.
type RuleAction struct {
	Kind   string `json:"kind"`   // "add_group", "skip", "break", "tag" or "fail"
	Group  string `json:"group"`  // the group add_group adds to; "" for the other kinds
	Tag    string `json:"tag"`    // the tag a tag action adds; "" for the other kinds
	Reason string `json:"reason"` // the reason a fail action records; "" for the other kinds
}

// RoutingStep is what one matching routing rule did to a commit.
type RoutingStep struct {
	// Rule is the rule's key in ReleaseNotes.Rules.
	Rule string `json:"rule"`
	// AddedGroups are the groups this rule newly added; [] when it added none.
	AddedGroups []string `json:"added_groups"`
	// AddedTags are the tags this rule newly added; [] when it added none.
	AddedTags []string `json:"added_tags"`
	// AddedFailures are the gate failure reasons this rule newly recorded; []
	// when it recorded none.
	AddedFailures []string `json:"added_failures"`
	// Stopped is true when this rule's break or skip ended evaluation.
	Stopped bool `json:"stopped"`
}
