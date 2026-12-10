package notes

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
