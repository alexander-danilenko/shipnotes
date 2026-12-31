package notes

import (
	"regexp"
	"time"

	"github.com/alexander-danilenko/shipnotes/internal/domain/routing"
)

// Settings are the configured rules the builder follows. The caller translates
// its config into these values, so this package never imports the config.
type Settings struct {
	// TicketSubject finds ticket keys in a commit's subject. Nil means Jira is
	// off: no commit carries a ticket, and Jira is never asked for anything.
	TicketSubject *regexp.Regexp
	// TicketBody, when set, also finds ticket keys in the full commit message.
	TicketBody *regexp.Regexp
	// Rules are the routing rules, in config order.
	Rules []routing.Rule
	// Groups are the configured group names; their order is the output order.
	Groups []string
	// Projects are the configured Jira projects; their order is the output order.
	Projects []ProjectName
	// TicketFields are the aliases of the configured Jira fields, in config
	// order; every ticket carries each one.
	TicketFields []string
	// Coordinates are the GitHub and Jira addresses the model's links are built on.
	Coordinates Coordinates
	// GeneratedAt is the time written as the notes' generation time; zero
	// leaves it empty.
	GeneratedAt time.Time
	// ReplaceTicketLinks turns each of a commit's own ticket keys in its topic
	// and body into a Markdown link to the ticket. No request checks that the
	// ticket exists.
	ReplaceTicketLinks bool
	// FailOn are the run-wide gate checks to apply: GateMissingTickets and
	// GateUngrouped. Empty turns them off; fail actions still apply.
	FailOn []GateCheck
	// Run is how the caller chose the range and shipped ref; it is written to
	// the notes as it is.
	Run Run
}

// ProjectName gives a Jira project its display title.
type ProjectName struct {
	Key   string
	Title string
}

// Coordinates are the repository web addresses used to build links in the notes.
// They are a small domain value object so no renderer has to import the
// infrastructure config package; the caller maps its settings onto this.
type Coordinates struct {
	// GithubBaseURL is the repository's web base, e.g. https://github.com/acme/widgets.
	GithubBaseURL string
	// JiraBaseURL is the Jira site base, e.g. https://acme.atlassian.net.
	JiraBaseURL string
}
