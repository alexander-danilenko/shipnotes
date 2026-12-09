package notes

// Group is one group of commits, with the tickets those commits carry. A ticket
// whose commits sit in several groups appears in each, listing only that
// group's commits, so a template can show "ticket, then its commits" per group.
type Group struct {
	// Commits are the hashes of the group's commits, oldest first.
	Commits []string `json:"commits"`
	// Tickets maps a ticket key to the hashes of this group's commits that
	// carry it, oldest first.
	Tickets map[string][]string `json:"tickets"`
	// TicketsOrder is the group's ticket keys, oldest ticket first.
	TicketsOrder []string `json:"tickets_order"`
}
