package notes

import (
	"regexp"
	"time"

	"github.com/alexander-danilenko/shipnotes/internal/domain/issue"
	"github.com/alexander-danilenko/shipnotes/internal/domain/routing"
)

// Settings are the configured rules the builder follows. The caller translates
// its config into these values, so this package never imports the config.
type Settings struct {
	// Jira is everything the builder needs to know about Jira. Nil means Jira
	// is off: no commit carries a ticket, and Jira is never asked for anything.
	Jira *Jira
	// Rules are the routing rules, in config order.
	Rules []routing.Rule
	// Groups are the configured group names; their order is the output order.
	Groups []string
	// GithubBaseURL is the repository's web base, e.g.
	// https://github.com/acme/widgets. The links to commits and pull requests
	// are built on it; "" leaves them empty.
	GithubBaseURL string
	// GeneratedAt is the time written as the notes' generation time; zero
	// leaves it empty.
	GeneratedAt time.Time
	// FailOn are the run-wide gate checks to apply: GateMissingTickets and
	// GateUngrouped. Empty turns them off; fail actions still apply.
	FailOn []GateCheck
	// Run is how the caller chose the range and shipped ref; it is written to
	// the notes as it is, with the filter query of Jira added.
	Run Run
}

// Jira is the Jira part of the settings. It exists only when Jira is on.
type Jira struct {
	// Issues loads the tickets.
	Issues issue.Provider
	// BaseURL is the Jira site base, e.g. https://acme.atlassian.net. The links
	// to tickets are built on it; "" leaves them empty.
	BaseURL string
	// FilterJQL is the jira.filter.jql query, or "" when none is set. It is only
	// written to the notes; the caller runs it and gives Build the keys.
	FilterJQL string
	// TicketSubject finds ticket keys in a commit's subject.
	TicketSubject *regexp.Regexp
	// TicketBody, when set, also finds ticket keys in the full commit message.
	TicketBody *regexp.Regexp
	// Projects are the configured Jira projects; their order is the output order.
	Projects []ProjectName
	// TicketFields are the aliases of the configured Jira fields, in config
	// order; every ticket carries each one.
	TicketFields []string
	// ReplaceTicketLinks turns each of a commit's own ticket keys in its topic
	// and body into a Markdown link to the ticket. No request checks that the
	// ticket exists.
	ReplaceTicketLinks bool
}

// ProjectName gives a Jira project its display title.
type ProjectName struct {
	Key   string
	Title string
}
