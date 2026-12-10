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
