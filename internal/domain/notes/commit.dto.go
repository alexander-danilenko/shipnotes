package notes

// Commit is one commit kept in the notes.
type Commit struct {
	Hash      string `json:"hash"`       // full 40-character hash
	ShortHash string `json:"short_hash"` // 7-character hash
	// URL is the commit's page on GitHub, or "" when the repository is unknown.
	URL   string `json:"url"`
	Topic string `json:"topic"` // first line of the message
	Body  string `json:"body"`  // full message, topic included
	// Authors are the commit author first, then any co-authors.
	Authors []string `json:"authors"`
	// Groups are the groups the commit joined, in the order it joined them.
	Groups []string `json:"groups"`
	// Tags are the labels the routing rules' tag actions added, in rule
	// order, without duplicates.
	Tags []string `json:"tags"`
	// Tickets are the keys of every ticket the commit carries, inside the Jira
	// filter or not; each ticket's MatchFilter tells which.
	Tickets []string `json:"tickets"`
	// PullRequests are the pull requests the topic refers to as "(#123)", in
	// the order they appear.
	PullRequests []PullRequest `json:"pull_requests"`
	// RoutedBy are the routing rules that matched, in order; [] when none did.
	RoutedBy []RoutingStep `json:"routed_by"`
	// AlreadyShipped is true when ShippedEvidence is not empty.
	AlreadyShipped  bool              `json:"already_shipped"`
	ShippedEvidence []ShippedEvidence `json:"shipped_evidence"`
}
