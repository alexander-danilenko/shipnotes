package notes

// ReleaseNotes is the whole model: every kept commit, the groups the routing rules put
// them in, and the Jira projects and tickets they carry, plus the record of how
// the run chose its inputs, what each routing rule matched, and the commits a
// rule skipped.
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
	RepositoryURL string `json:"repository_url"`
	// Run is how the run chose its range and shipped ref.
	Run          Run               `json:"run"`
	Commits      map[string]Commit `json:"commits"`
	CommitsOrder []string          `json:"commits_order"` // oldest commit first
	// SkippedCommits are the commits a routing rule's skip dropped, keyed by
	// full hash; they are in no group and carry no tickets.
	SkippedCommits      map[string]SkippedCommit `json:"skipped_commits"`
	SkippedCommitsOrder []string                 `json:"skipped_commits_order"` // oldest commit first
	// Groups maps a group name to its commits and its own ticket index.
	Groups      map[string]Group `json:"groups"`
	GroupsOrder []string         `json:"groups_order"` // config order, then the rest alphabetically
	// Ungrouped are the hashes of the commits no routing rule put in a group, oldest first.
	Ungrouped []string `json:"ungrouped"`
	// Rules maps a routing rule's id to the rule and the commits it matched.
	Rules      map[string]Rule    `json:"rules"`
	RulesOrder []string           `json:"rules_order"` // config order
	Projects   map[string]Project `json:"projects"`
	// ProjectsOrder is the config order, then the rest alphabetically.
	ProjectsOrder []string          `json:"projects_order"`
	Tickets       map[string]Ticket `json:"tickets"`
	TicketsOrder  []string          `json:"tickets_order"` // oldest ticket first
	// TicketFieldsOrder are the aliases of the configured Jira fields, in
	// jira.fields order: the keys of every ticket's Fields.
	TicketFieldsOrder []string `json:"ticket_fields_order"`
	// MissingTickets are the keys of the tickets the Jira filter query returned
	// that no commit in the range carries, oldest first. Each is in Tickets,
	// with MissingInRange set.
	MissingTickets []string `json:"missing_tickets"`
	// GateFailures are the reasons the release gate failed, in order: the
	// routing rules' fail actions, commit by commit, oldest first; then the
	// Ungrouped commits and the missing tickets, when fail_on lists them.
	// Empty when the gate passes.
	GateFailures []GateFailure `json:"gate_failures"`
}
