package notes

// RuleAction is one action of a routing rule.
type RuleAction struct {
	Kind  string `json:"kind"`  // "add_group", "skip" or "break"
	Group string `json:"group"` // the group add_group adds to; "" for skip and break
}
