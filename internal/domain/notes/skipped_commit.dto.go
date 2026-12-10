package notes

// SkippedCommit is a commit a routing rule's skip action dropped from the
// notes. Its text is raw: the preprocessors do not run on skipped commits.
type SkippedCommit struct {
	Hash      string `json:"hash"`       // full 40-character hash
	ShortHash string `json:"short_hash"` // 7-character hash
	// URL is the commit's page on GitHub, or "" when the repository is unknown.
	URL   string `json:"url"`
	Topic string `json:"topic"` // first line of the message
	Body  string `json:"body"`  // full message, topic included
	// Authors are the commit author first, then any co-authors.
	Authors []string `json:"authors"`
	// RoutedBy are the rules that matched, in order; the last one skipped it.
	RoutedBy []RoutingStep `json:"routed_by"`
	// AlreadyShipped is true when ShippedEvidence is not empty.
	AlreadyShipped  bool              `json:"already_shipped"`
	ShippedEvidence []ShippedEvidence `json:"shipped_evidence"`
}
