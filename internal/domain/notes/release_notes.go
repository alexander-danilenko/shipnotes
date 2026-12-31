package notes

import (
	"github.com/alexander-danilenko/shipnotes/internal/domain/commit"
)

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
	// that no commit in the range (with Run.Workdirs: no selected commit)
	// carries, oldest first. Each is in Tickets, with MissingInRange set.
	MissingTickets []string `json:"missing_tickets"`
	// GateFailures are the reasons the release gate failed, in order: the
	// routing rules' fail actions, commit by commit, oldest first; then the
	// Ungrouped commits and the missing tickets, when fail_on lists them.
	// Empty when the gate passes.
	GateFailures []GateFailure `json:"gate_failures"`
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

// PullRequest is a pull request a commit's topic refers to.
type PullRequest struct {
	Number int `json:"number"`
	// URL is the pull request's page on GitHub, or "" when the repository is unknown.
	URL string `json:"url"`
}

// ShippedEvidence is one reason a commit counts as already shipped. It is
// self-contained because the commit it names may sit on the shipped ref,
// outside every map in the notes.
type ShippedEvidence struct {
	Method commit.EvidenceMethod `json:"method"`
	// Hash is the full hash of the other commit: the copy on the shipped ref,
	// or the paired commit in the range.
	Hash      string `json:"hash"`
	ShortHash string `json:"short_hash"`
	// URL is that commit's page on GitHub, or "" when the repository is unknown.
	URL      string           `json:"url"`
	Location EvidenceLocation `json:"location"`
	// Ref is the shipped ref for a shipped_ref_trailer entry; "" otherwise.
	Ref string `json:"ref"`
}

// EvidenceLocation says where the commit a piece of shipped evidence names can
// be found. Its values are the JSON output's spelling.
type EvidenceLocation string

const (
	// InCommits: the commit is a key of ReleaseNotes.Commits.
	InCommits EvidenceLocation = "commits"
	// InSkippedCommits: the commit is a key of ReleaseNotes.SkippedCommits.
	InSkippedCommits EvidenceLocation = "skipped_commits"
	// OnShippedRef: the commit is outside the range, on the shipped ref.
	OnShippedRef EvidenceLocation = "shipped_ref"
	// InFilteredOut: the commit is in the range, but outside Run.Workdirs, so
	// the notes only count it.
	InFilteredOut EvidenceLocation = "filtered_out"
)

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
	// Tags are the tags of the ticket's commits, without duplicates, in the
	// order its commits (oldest first) first carry them.
	Tags []string `json:"tags"`
	// Fields are the configured Jira fields (jira.fields), keyed by alias. Every
	// alias in ReleaseNotes.TicketFieldsOrder is present, "" when the field is
	// empty, could not be read, or Jira did not return the ticket.
	Fields map[string]string `json:"fields"`
}
