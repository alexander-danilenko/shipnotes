package conditions_test

import (
	"testing"

	"github.com/alexander-danilenko/shipnotes/internal/domain/routing"
	"github.com/alexander-danilenko/shipnotes/internal/domain/routing/conditions"
)

// build makes the condition a registry key names, from a regex literal or a bool.
//
//nolint:ireturn // reason: each registry entry builds its own concrete condition type.
func build(t *testing.T, key string, value any) routing.Condition {
	t.Helper()

	definition, ok := conditions.Lookup(key)
	if !ok {
		t.Fatalf("no condition %q in the registry", key)
	}

	switch v := value.(type) {
	case string:
		re, err := routing.ParseRegex(v)
		if err != nil {
			t.Fatalf("ParseRegex(%q): %v", v, err)
		}

		return definition.Regex(re)
	case bool:
		return definition.Bool(v)
	default:
		t.Fatalf("unsupported value %T", value)

		return nil
	}
}

func TestConditions(t *testing.T) {
	inFilter := routing.Ticket{Title: "Checkout", InFilter: true}
	outOfFilter := routing.Ticket{Title: "Login page", InFilter: false}

	cases := []struct {
		name   string
		key    string
		value  any
		commit routing.Commit
		want   bool
	}{
		{"subject matches the first line, ignoring case", "subject", "/^feat/i", routing.Commit{Subject: "Feat: x"}, true},
		{"subject does not match mid-line", "subject", "/^feat/i", routing.Commit{Subject: "fix: feat"}, false},
		{"body matches a footer on a later line", "body", "/^BREAKING CHANGE:/m", routing.Commit{Body: "feat: x\n\nBREAKING CHANGE: y"}, true},
		{"already_shipped true holds for a shipped commit", "already_shipped", true, routing.Commit{AlreadyShipped: true}, true},
		{"already_shipped true fails for an unshipped commit", "already_shipped", true, routing.Commit{}, false},
		{"already_shipped false holds for an unshipped commit", "already_shipped", false, routing.Commit{}, true},
		{"already_shipped false fails for a shipped commit", "already_shipped", false, routing.Commit{AlreadyShipped: true}, false},
		{"ticket_filter_match true holds when one ticket is in the filter", "ticket_filter_match", true, routing.Commit{Tickets: []routing.Ticket{inFilter, outOfFilter}}, true},
		{"ticket_filter_match false holds when one ticket is outside the filter", "ticket_filter_match", false, routing.Commit{Tickets: []routing.Ticket{inFilter, outOfFilter}}, true},
		{"ticket_filter_match false fails when every ticket is in the filter", "ticket_filter_match", false, routing.Commit{Tickets: []routing.Ticket{inFilter}}, false},
		{"ticket_filter_match true fails without tickets", "ticket_filter_match", true, routing.Commit{}, false},
		{"ticket_filter_match false fails without tickets", "ticket_filter_match", false, routing.Commit{}, false},
		{"ticket_title holds when the second ticket matches", "ticket_title", "/login/i", routing.Commit{Tickets: []routing.Ticket{inFilter, outOfFilter}}, true},
		{"ticket_title fails without tickets", "ticket_title", "/.*/", routing.Commit{}, false},
		{"ticket_title skips an empty title", "ticket_title", "/^$/", routing.Commit{Tickets: []routing.Ticket{{}}}, false},
		{"ticket_status_label matches the status", "ticket_status_label", "/^done$/i", routing.Commit{Tickets: []routing.Ticket{{Status: "Done"}}}, true},
		{"ticket_status_label fails without tickets", "ticket_status_label", "/.*/", routing.Commit{}, false},
		{"ticket_project_code matches the project key", "ticket_project_code", "/^FE$/", routing.Commit{Tickets: []routing.Ticket{{ProjectKey: "FE"}}}, true},
		{"ticket_project_code fails for another project", "ticket_project_code", "/^FE$/", routing.Commit{Tickets: []routing.Ticket{{ProjectKey: "BE"}}}, false},
		{"ticket_project_name matches the project name", "ticket_project_name", "/consumer/i", routing.Commit{Tickets: []routing.Ticket{{ProjectName: "Consumer"}}}, true},
		{"ticket_project_name fails without tickets", "ticket_project_name", "/.*/", routing.Commit{}, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := build(t, tc.key, tc.value).Holds(tc.commit); got != tc.want {
				t.Errorf("%s: %v on %+v = %v, want %v", tc.key, tc.value, tc.commit, got, tc.want)
			}
		})
	}
}

// Covers the "not" acceptance example: one ticket outside the filter makes
// "every ticket was returned" false.
func TestEveryTicketInFilterIsWrittenWithNot(t *testing.T) {
	commit := routing.Commit{Tickets: []routing.Ticket{{InFilter: true}, {InFilter: false}}}
	everyTicketReturned := routing.Not{Of: build(t, "ticket_filter_match", false)}

	if everyTicketReturned.Holds(commit) {
		t.Error("not: {ticket_filter_match: false} holds for a commit with a ticket outside the filter")
	}
}

// Covers the revert acceptance example: and + not over subject.
func TestRevertButNotReapply(t *testing.T) {
	rule := routing.All{build(t, "subject", `/^revert\b/i`), routing.Not{Of: build(t, "subject", `/^reapply\b/i`)}}

	if !rule.Holds(routing.Commit{Subject: "revert: x"}) {
		t.Error("the revert rule does not match \"revert: x\"")
	}
}
