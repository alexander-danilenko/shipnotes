package notes

// RuleAction is one action of a routing rule.
type RuleAction struct {
	Kind   string `json:"kind"`   // "add_group", "skip", "break", "tag" or "fail"
	Group  string `json:"group"`  // the group add_group adds to; "" for the other kinds
	Tag    string `json:"tag"`    // the tag a tag action adds; "" for the other kinds
	Reason string `json:"reason"` // the reason a fail action records; "" for the other kinds
}
