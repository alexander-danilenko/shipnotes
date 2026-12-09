package notes_test

import (
	"testing"

	"github.com/alexander-danilenko/shipnotes/internal/domain/commit"
	"github.com/alexander-danilenko/shipnotes/internal/domain/issue"
	"github.com/alexander-danilenko/shipnotes/internal/domain/notes"
)

func TestReplaceTicketLinksLinksOnlyTheCommitsOwnKeys(t *testing.T) {
	c := mkCommit("a1", "FE-1: fix")
	c.Message = "FE-1: fix\n\nrefs fe-2, not FE-12 or OPS-9.\n" +
		"See https://acme.atlassian.net/browse/FE-1 and [FE-1](https://example.com)."
	provider := &fakeProvider{issues: []issue.Issue{mkIssue("FE-1", "Done", day(1)), mkIssue("FE-2", "Done", day(2))}}
	settings := notes.Settings{
		TicketSubject:      jiraKeys,
		TicketBody:         mustRegex(t, "/refs ([a-z]+-[0-9]+)/i"),
		Coordinates:        notes.Coordinates{JiraBaseURL: "https://acme.atlassian.net/jira"},
		ReplaceTicketLinks: true,
	}

	model := build(t, provider, settings, []commit.Commit{c}, nil)

	assertEqual(t, "topic", model.Commits["a1"].Topic, "[FE-1](https://acme.atlassian.net/browse/FE-1): fix")
	// The key keeps its written case in the text and is upper-cased in the URL.
	// A longer key, a key the commit does not carry, a URL and an existing
	// link are left alone.
	assertEqual(t, "body", model.Commits["a1"].Body, "[FE-1](https://acme.atlassian.net/browse/FE-1): fix\n\n"+
		"refs [fe-2](https://acme.atlassian.net/browse/FE-2), not FE-12 or OPS-9.\n"+
		"See https://acme.atlassian.net/browse/FE-1 and [FE-1](https://example.com).")
}

func TestTicketKeysStayPlainWhenReplaceIsOff(t *testing.T) {
	provider := &fakeProvider{issues: []issue.Issue{mkIssue("FE-1", "Done", day(1))}}
	settings := notes.Settings{TicketSubject: jiraKeys, Coordinates: notes.Coordinates{JiraBaseURL: "https://acme.atlassian.net"}}

	model := build(t, provider, settings, []commit.Commit{mkCommit("a1", "FE-1: fix")}, nil)

	assertEqual(t, "topic", model.Commits["a1"].Topic, "FE-1: fix")
}
