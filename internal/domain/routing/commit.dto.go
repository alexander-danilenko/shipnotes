package routing

// Commit is what the routing rules can see of one commit.
type Commit struct {
	// Subject is the first line of the commit message.
	Subject string
	// Body is the full commit message.
	Body string
	// AlreadyShipped is true when git shows the commit's change already went out.
	AlreadyShipped bool
	// Tickets holds one entry per ticket the commit carries; it is empty when
	// the commit has no tickets or Jira is off.
	Tickets []Ticket
}
