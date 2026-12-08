// Package notes is the shipnotes domain: the data model that describes a set
// of release notes and the builder that assembles it from commits, tickets and
// the routing rules' decisions. It depends on the commit, issue and routing
// domains and on the report and renderer ports — never on git, Jira, the
// filesystem, or the terminal.
package notes

// Coordinates are the repository web addresses used to build links in the notes.
// They are a small domain value object so no renderer has to import the
// infrastructure config package; the caller maps its settings onto this.
type Coordinates struct {
	// GithubBaseURL is the repository's web base, e.g. https://github.com/acme/widgets.
	GithubBaseURL string
	// JiraBaseURL is the Jira site base, e.g. https://acme.atlassian.net.
	JiraBaseURL string
}

// ReleaseNotes is the whole model: every kept commit, the groups the routing rules put
// them in, and the Jira projects and tickets they carry.
//
// The model is index-rich so a Markdown template, which sees exactly this JSON,
// can iterate over anything and reference anything without computing it: each
// "*_order" list says in which order to show the entries of the map next to it,
// entries refer to each other by key (a commit lists its tickets, a ticket lists
// its commits, a group indexes its own tickets), and every link is a complete
// URL stored on the object it belongs to.
//
// The JSON tags are the `--format=json` output and the shape documented in
// schema/shipnotes-output.schema.json, so do not rename them. Every list and map is non-nil,
// so an empty one is written as [] or {}, never null.
type ReleaseNotes struct {
	// GeneratedAt is when the notes were built, RFC 3339, or "" when unknown.
	GeneratedAt string `json:"generated_at"`
	// RepositoryURL is the GitHub repository's web address, or "" when unknown.
	RepositoryURL string            `json:"repository_url"`
	Commits       map[string]Commit `json:"commits"`
	CommitsOrder  []string          `json:"commits_order"` // oldest commit first
	// Groups maps a group name to its commits and its own ticket index.
	Groups      map[string]Group `json:"groups"`
	GroupsOrder []string         `json:"groups_order"` // config order, then the rest alphabetically
	// Ungrouped are the hashes of the commits no routing rule put in a group, oldest first.
	Ungrouped []string           `json:"ungrouped"`
	Projects  map[string]Project `json:"projects"`
	// ProjectsOrder is the config order, then the rest alphabetically.
	ProjectsOrder []string          `json:"projects_order"`
	Tickets       map[string]Ticket `json:"tickets"`
	TicketsOrder  []string          `json:"tickets_order"` // oldest ticket first
	// MissingTickets are the keys of the tickets the Jira filter query returned
	// that no commit in the range carries, oldest first. Each is in Tickets,
	// with MissingInRange set.
	MissingTickets []string `json:"missing_tickets"`
}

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
	// Tickets are the keys of every ticket the commit carries, inside the Jira
	// filter or not; each ticket's MatchFilter tells which.
	Tickets []string `json:"tickets"`
	// PullRequests are the pull requests the topic refers to as "(#123)", in
	// the order they appear.
	PullRequests []PullRequest `json:"pull_requests"`
}

// PullRequest is a pull request a commit's topic refers to.
type PullRequest struct {
	Number int `json:"number"`
	// URL is the pull request's page on GitHub, or "" when the repository is unknown.
	URL string `json:"url"`
}

// Project is one Jira project that has tickets in the notes.
type Project struct {
	Key   string `json:"key"`
	Title string `json:"title"`
	// Tickets are the project's ticket keys, oldest ticket first.
	Tickets []string `json:"tickets"`
}

// Ticket is one Jira ticket. Title, status and creation date are empty when
// Jira did not return the ticket (a mistyped key, or no permission to see it).
type Ticket struct {
	Key       string `json:"key"`
	Project   string `json:"project"`
	Title     string `json:"title"`
	Status    string `json:"status"`
	CreatedAt string `json:"created_at"` // RFC 3339, or "" when unknown
	// URL is the ticket's Jira page, or "" when the Jira site is unknown.
	URL string `json:"url"`
	// MatchFilter is true when jira.filter.jql returned the ticket, or when no
	// filter is set; false for a ticket outside the filter's result.
	MatchFilter bool `json:"match_filter"`
	// MissingInRange is true for a ticket the filter returned that no commit in
	// the range carries; such a ticket has no commits.
	MissingInRange bool `json:"missing_in_range"`
	// Commits are the hashes of the ticket's commits, oldest first.
	Commits []string `json:"commits"`
}
