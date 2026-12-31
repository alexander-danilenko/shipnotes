package notes_test

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/alexander-danilenko/shipnotes/internal/domain/commit"
	"github.com/alexander-danilenko/shipnotes/internal/domain/issue"
	"github.com/alexander-danilenko/shipnotes/internal/domain/notes"
	"github.com/alexander-danilenko/shipnotes/internal/domain/routing"
	"github.com/alexander-danilenko/shipnotes/internal/domain/routing/conditions"
)

// fakeProvider answers like Jira: it returns the known issues among the keys
// asked for, and remembers every request.
type fakeProvider struct {
	issues   []issue.Issue
	requests [][]string
	err      error
}

func (f *fakeProvider) LoadByKeys(_ context.Context, keys []string) ([]issue.Issue, error) {
	f.requests = append(f.requests, keys)

	var found []issue.Issue

	for _, known := range f.issues {
		if slices.Contains(keys, known.Key) {
			found = append(found, known)
		}
	}

	return found, f.err
}

// warnRecorder keeps the builder's warnings and details, without any infrastructure import.
type warnRecorder struct{ warns, dims []string }

func (*warnRecorder) Status(string)         {}
func (*warnRecorder) Success(string)        {}
func (*warnRecorder) Failure(string)        {}
func (w *warnRecorder) Dim(message string)  { w.dims = append(w.dims, message) }
func (w *warnRecorder) Warn(message string) { w.warns = append(w.warns, message) }

// jiraKeys is the default ticket pattern: a `PROJ-123` key at the subject start.
var jiraKeys = regexp.MustCompile(`(?i)^[a-z]+-[0-9]+`)

func mustRegex(t *testing.T, literal string) *regexp.Regexp {
	t.Helper()

	re, err := routing.ParseRegex(literal)
	if err != nil {
		t.Fatalf("ParseRegex(%q): %v", literal, err)
	}

	return re
}

// when builds the registered condition key with a regex literal or a bool.
//
//nolint:ireturn // reason: each registry entry builds its own concrete condition type.
func when(t *testing.T, key string, value any) routing.Condition {
	t.Helper()

	definition, ok := conditions.Lookup(key)
	if !ok {
		t.Fatalf("no condition %q", key)
	}

	if literal, isRegex := value.(string); isRegex {
		return definition.Regex(mustRegex(t, literal))
	}

	want, _ := value.(bool)

	return definition.Bool(want)
}

// addTo is the action list that adds a commit to group.
func addTo(group string) []routing.Action {
	return []routing.Action{{Kind: routing.AddGroup, Group: group}}
}

// rule builds a routing rule that adds group when the subject matches literal.
func rule(t *testing.T, literal, group string) routing.Rule {
	t.Helper()

	return routing.Rule{When: when(t, "subject", literal), Actions: addTo(group)}
}

// skipRule builds a routing rule that skips commits whose subject matches literal.
func skipRule(t *testing.T, literal string) routing.Rule {
	t.Helper()

	return routing.Rule{
		When:    when(t, "subject", literal),
		Actions: []routing.Action{{Kind: routing.Skip}, {Kind: routing.Break}},
	}
}

func mkCommit(hash, topic string) commit.Commit {
	return commit.Commit{
		CanonicalHash: hash, Hash: hash[:min(7, len(hash))], Topic: topic, Message: topic, Authors: []string{"Jane"},
	}
}

func mkIssue(key, status string, created time.Time) issue.Issue {
	project, _, _ := strings.Cut(key, "-")

	return issue.Issue{Key: key, Title: key + " title", Status: status, Project: project, Created: created}
}

func day(n int) time.Time { return time.Date(2026, 1, n, 9, 0, 0, 0, time.UTC) }

// build runs the builder over commits. With Jira on, the tickets come from provider.
func build(t *testing.T, provider *fakeProvider, settings notes.Settings, commits []commit.Commit, filter []string) notes.ReleaseNotes {
	t.Helper()

	if settings.Jira != nil {
		jira := *settings.Jira // a copy, because subtests share the settings
		jira.Issues = provider
		settings.Jira = &jira
	}

	model, err := notes.NewBuilder(nil, &warnRecorder{}, settings).Build(context.Background(), commits, filter)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}

	return model
}

func assertEqual[T any](t *testing.T, what string, got, want T) {
	t.Helper()

	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s = %#v, want %#v", what, got, want)
	}
}

func TestTicketListsItsCommitsInCommitOrder(t *testing.T) {
	commits := []commit.Commit{mkCommit("a1", "FE-1: one"), mkCommit("b2", "FE-1: two"), mkCommit("c3", "FE-1: three")}
	provider := &fakeProvider{issues: []issue.Issue{mkIssue("FE-1", "Done", day(1))}}

	model := build(t, provider, notes.Settings{Jira: &notes.Jira{TicketSubject: jiraKeys}}, commits, nil)

	assertEqual(t, "tickets.FE-1.commits", model.Tickets["FE-1"].Commits, []string{"a1", "b2", "c3"})
	assertEqual(t, "commits_order", model.CommitsOrder, []string{"a1", "b2", "c3"})
	assertEqual(t, "commits.a1.tickets", model.Commits["a1"].Tickets, []string{"FE-1"})
}

func TestGroupsOrderIsConfigOrderThenAlphabetical(t *testing.T) {
	commits := []commit.Commit{
		mkCommit("a1", "zeta: x"), mkCommit("b2", "fix: y"), mkCommit("c3", "feat: z"), mkCommit("d4", "alpha: w"),
	}
	settings := notes.Settings{
		Rules: []routing.Rule{
			rule(t, "/^zeta/", "Zeta"), rule(t, "/^fix/", "Fixes"), rule(t, "/^feat/", "Features"), rule(t, "/^alpha/", "Alpha"),
		},
		Groups: []string{"Features", "Fixes", "Docs"}, // Docs has no commits: left out
	}

	model := build(t, &fakeProvider{}, settings, commits, nil)

	assertEqual(t, "groups_order", model.GroupsOrder, []string{"Features", "Fixes", "Alpha", "Zeta"})
	assertEqual(t, "groups.Fixes.commits", model.Groups["Fixes"].Commits, []string{"b2"})
}

func TestProjectsOrderIsConfigOrderThenTheRest(t *testing.T) {
	commits := []commit.Commit{mkCommit("a1", "ZZ-1: a"), mkCommit("b2", "AA-1: b"), mkCommit("c3", "FE-1: c")}
	jiraProject := mkIssue("AA-1", "Done", day(2))
	jiraProject.ProjectName = "Alpha (from Jira)"
	provider := &fakeProvider{issues: []issue.Issue{mkIssue("ZZ-1", "Done", day(1)), jiraProject, mkIssue("FE-1", "Done", day(3))}}
	settings := notes.Settings{
		Jira: &notes.Jira{
			TicketSubject: jiraKeys,
			Projects:      []notes.ProjectName{{Key: "FE", Title: "Frontend"}, {Key: "NONE", Title: "Unused"}},
		},
	}

	model := build(t, provider, settings, commits, nil)

	assertEqual(t, "projects_order", model.ProjectsOrder, []string{"FE", "AA", "ZZ"})
	assertEqual(t, "projects.FE", model.Projects["FE"],
		notes.Project{Key: "FE", Title: "Frontend", Tickets: []string{"FE-1"}})
	assertEqual(t, "projects.AA.title", model.Projects["AA"].Title, "Alpha (from Jira)")
	assertEqual(t, "projects.ZZ.title", model.Projects["ZZ"].Title, "ZZ")
}

func TestTicketsOrderByCreationThenKey(t *testing.T) {
	commits := []commit.Commit{
		mkCommit("a1", "FE-10: a"), mkCommit("b2", "FE-9: b"), mkCommit("c3", "FE-3: c"), mkCommit("d4", "FE-77: unknown"),
		mkCommit("e5", "FE-50: d"),
	}
	provider := &fakeProvider{issues: []issue.Issue{
		mkIssue("FE-10", "Done", day(2)), mkIssue("FE-9", "Done", day(2)), mkIssue("FE-3", "Done", day(5)),
		mkIssue("FE-50", "Done", time.Date(2026, 1, 2, 8, 0, 0, 0, time.FixedZone("-0200", -2*3600))), // 10:00 UTC
	}}

	model := build(t, provider, notes.Settings{Jira: &notes.Jira{TicketSubject: jiraKeys}}, commits, nil)

	// FE-9 and FE-10 share a date, so the key number decides; FE-50 is an hour
	// later once its zone is applied; FE-77 has no date, so it goes last.
	assertEqual(t, "tickets_order", model.TicketsOrder, []string{"FE-9", "FE-10", "FE-50", "FE-3", "FE-77"})
	assertEqual(t, "tickets.FE-3.created_at", model.Tickets["FE-3"].CreatedAt, "2026-01-05T09:00:00Z")
	assertEqual(t, "tickets.FE-77", model.Tickets["FE-77"],
		notes.Ticket{Key: "FE-77", Project: "FE", MatchFilter: true, Commits: []string{"d4"}, Tags: []string{}, Fields: map[string]string{}})
}

// Every configured field alias is on every ticket, "" when Jira did not send
// it or did not return the ticket, and ticket_fields_order keeps config order.
func TestTicketFieldsOnEveryTicket(t *testing.T) {
	flagged := mkIssue("FE-1", "Done", day(1))
	flagged.Fields = map[string]string{"flagged": "Impediment", "fix_versions": "1.2.0"}
	provider := &fakeProvider{issues: []issue.Issue{flagged}}
	settings := notes.Settings{Jira: &notes.Jira{TicketSubject: jiraKeys, TicketFields: []string{"flagged", "fix_versions"}}}

	model := build(t, provider, settings, []commit.Commit{mkCommit("a1", "FE-1: x"), mkCommit("b2", "FE-404: y")}, nil)

	assertEqual(t, "ticket_fields_order", model.TicketFieldsOrder, []string{"flagged", "fix_versions"})
	assertEqual(t, "tickets.FE-1.fields", model.Tickets["FE-1"].Fields,
		map[string]string{"flagged": "Impediment", "fix_versions": "1.2.0"})
	assertEqual(t, "tickets.FE-404.fields", model.Tickets["FE-404"].Fields,
		map[string]string{"flagged": "", "fix_versions": ""})
}

// outsideRule adds a commit carrying a ticket outside the filter to group.
func outsideRule(t *testing.T, group string) routing.Rule {
	t.Helper()

	return routing.Rule{When: when(t, "ticket_filter_match", false), Actions: addTo(group)}
}

// Covers AE1 and AE5.
func TestFilterKeepsOutsideTicketsAndFlagsThem(t *testing.T) {
	commits := []commit.Commit{mkCommit("a1", "FE-1: in"), mkCommit("b2", "FE-9: both\n\nAlso FE-1")}
	provider := &fakeProvider{issues: []issue.Issue{mkIssue("FE-1", "Done", day(1)), mkIssue("FE-9", "Done", day(2))}}
	settings := notes.Settings{
		Jira:  &notes.Jira{TicketSubject: jiraKeys, TicketBody: regexp.MustCompile(`FE-[0-9]+`)},
		Rules: []routing.Rule{outsideRule(t, "Outside Release"), {Actions: addTo("All")}},
	}

	model := build(t, provider, settings, commits, []string{"FE-1"})

	assertEqual(t, "tickets_order", model.TicketsOrder, []string{"FE-1", "FE-9"})
	assertEqual(t, "projects.FE.tickets", model.Projects["FE"].Tickets, []string{"FE-1", "FE-9"})
	assertEqual(t, "tickets.FE-1.match_filter", model.Tickets["FE-1"].MatchFilter, true)
	assertEqual(t, "tickets.FE-9.match_filter", model.Tickets["FE-9"].MatchFilter, false)
	assertEqual(t, "commits.b2.tickets", model.Commits["b2"].Tickets, []string{"FE-9", "FE-1"})
	assertEqual(t, "commits.b2.groups", model.Commits["b2"].Groups, []string{"Outside Release", "All"})
	assertEqual(t, "commits.a1.groups", model.Commits["a1"].Groups, []string{"All"})
	assertEqual(t, "groups.Outside Release.tickets_order", model.Groups["Outside Release"].TicketsOrder, []string{"FE-1", "FE-9"})
	assertEqual(t, "groups.All.tickets_order", model.Groups["All"].TicketsOrder, []string{"FE-1", "FE-9"})
}

// Covers AE2 and AE3.
func TestNoFilterEveryTicketMatches(t *testing.T) {
	commits := []commit.Commit{mkCommit("a1", "FE-9: x"), mkCommit("b2", "no ticket")}
	provider := &fakeProvider{issues: []issue.Issue{mkIssue("FE-9", "Done", day(1))}}
	settings := notes.Settings{Jira: &notes.Jira{TicketSubject: jiraKeys}, Rules: []routing.Rule{
		outsideRule(t, "Outside"),
		{When: routing.Not{Of: when(t, "ticket_filter_match", false)}, Actions: addTo("Release")},
	}}

	model := build(t, provider, settings, commits, nil)

	assertEqual(t, "tickets.FE-9.match_filter", model.Tickets["FE-9"].MatchFilter, true)
	assertEqual(t, "groups", groupCommits(model), map[string][]string{"Release": {"a1", "b2"}})
}

func TestFilterThatMatchedNothingPutsEveryTicketOutside(t *testing.T) {
	commits := []commit.Commit{mkCommit("a1", "FE-1: x"), mkCommit("b2", "no ticket")}
	settings := notes.Settings{Jira: &notes.Jira{TicketSubject: jiraKeys}, Rules: []routing.Rule{outsideRule(t, "Outside")}}

	model := build(t, &fakeProvider{}, settings, commits, []string{})

	assertEqual(t, "groups", groupCommits(model), map[string][]string{"Outside": {"a1"}})
	assertEqual(t, "tickets.FE-1.match_filter", model.Tickets["FE-1"].MatchFilter, false)
}

func TestMissingTickets(t *testing.T) {
	provider := &fakeProvider{issues: []issue.Issue{mkIssue("FE-1", "Done", day(1)), mkIssue("FE-9", "To Do", day(9))}}
	settings := notes.Settings{Jira: &notes.Jira{TicketSubject: jiraKeys}}

	t.Run("a filter ticket no commit carries is missing", func(t *testing.T) {
		model := build(t, provider, settings, []commit.Commit{mkCommit("a1", "FE-1: x")}, []string{"FE-1", "FE-9"})

		assertEqual(t, "missing_tickets", model.MissingTickets, []string{"FE-9"})
		assertEqual(t, "tickets.FE-9", model.Tickets["FE-9"], notes.Ticket{
			Key: "FE-9", Project: "FE", Title: "FE-9 title", Status: "To Do", CreatedAt: "2026-01-09T09:00:00Z",
			MatchFilter: true, MissingInRange: true, Commits: []string{}, Tags: []string{}, Fields: map[string]string{},
		})
		assertEqual(t, "tickets.FE-1.missing_in_range", model.Tickets["FE-1"].MissingInRange, false)
		assertEqual(t, "tickets_order", model.TicketsOrder, []string{"FE-1", "FE-9"})
		assertEqual(t, "projects.FE.tickets", model.Projects["FE"].Tickets, []string{"FE-1", "FE-9"})
		assertEqual(t, "groups", groupCommits(model), map[string][]string{})
	})

	t.Run("a missing ticket brings its project", func(t *testing.T) {
		withBackend := &fakeProvider{issues: []issue.Issue{mkIssue("FE-1", "Done", day(1)), mkIssue("BE-2", "To Do", day(2))}}
		grouping := settings
		grouping.Rules = []routing.Rule{rule(t, "/^FE/", "Frontend")}

		model := build(t, withBackend, grouping, []commit.Commit{mkCommit("a1", "FE-1: x")}, []string{"FE-1", "BE-2"})

		assertEqual(t, "missing_tickets", model.MissingTickets, []string{"BE-2"})
		assertEqual(t, "projects_order", model.ProjectsOrder, []string{"BE", "FE"})
		assertEqual(t, "projects.BE.tickets", model.Projects["BE"].Tickets, []string{"BE-2"})
		assertEqual(t, "groups.Frontend.tickets_order", model.Groups["Frontend"].TicketsOrder, []string{"FE-1"})
	})

	t.Run("a project whose only ticket is missing still gets its title", func(t *testing.T) {
		backend := mkIssue("BE-2", "To Do", day(2))
		backend.ProjectName = "Backend"
		withBackend := &fakeProvider{issues: []issue.Issue{mkIssue("FE-1", "Done", day(1)), backend}}

		model := build(t, withBackend, settings, []commit.Commit{mkCommit("a1", "FE-1: x")}, []string{"FE-1", "BE-2"})

		assertEqual(t, "projects.BE.title", model.Projects["BE"].Title, "Backend")
	})

	t.Run("no filter: empty, not null", func(t *testing.T) {
		model := build(t, provider, settings, []commit.Commit{mkCommit("a1", "FE-1: x")}, nil)

		out, err := json.Marshal(model)
		if err != nil {
			t.Fatal(err)
		}

		if !strings.Contains(string(out), `"missing_tickets":[]`) {
			t.Errorf("JSON = %s, want missing_tickets: []", out)
		}
	})

	t.Run("a ticket whose only commit is skipped is not missing", func(t *testing.T) {
		skipping := settings
		skipping.Rules = []routing.Rule{skipRule(t, "/^FE-1/")}

		model := build(t, provider, skipping, []commit.Commit{mkCommit("a1", "FE-1: x")}, []string{"FE-1"})

		assertEqual(t, "missing_tickets", model.MissingTickets, []string{})
		assertEqual(t, "tickets", model.Tickets, map[string]notes.Ticket{})
	})
}

// Covers AE5.
func TestJiraOffGroupsBySubjectOnly(t *testing.T) {
	settings := notes.Settings{Rules: []routing.Rule{rule(t, "/^feat/i", "Features")}}

	// There is no provider, so a request for the filter's key would panic.
	model := build(t, nil, settings, []commit.Commit{mkCommit("a1", "feat: FE-1 thing")}, []string{"FE-1"})

	assertEqual(t, "groups", groupCommits(model), map[string][]string{"Features": {"a1"}})
	assertEqual(t, "tickets", model.Tickets, map[string]notes.Ticket{})
	assertEqual(t, "projects", model.Projects, map[string]notes.Project{})
	assertEqual(t, "missing_tickets", model.MissingTickets, []string{})
	assertEqual(t, "commits.a1.tickets", model.Commits["a1"].Tickets, []string{})
}

func TestSkippedCommitAppearsNowhere(t *testing.T) {
	commits := []commit.Commit{mkCommit("a1", "FE-1: keep"), mkCommit("b2", "FE-2: Merge branch x")}
	provider := &fakeProvider{issues: []issue.Issue{mkIssue("FE-1", "Done", day(1)), mkIssue("FE-2", "Done", day(2))}}
	settings := notes.Settings{
		Jira:  &notes.Jira{TicketSubject: jiraKeys},
		Rules: []routing.Rule{skipRule(t, "/merge/i"), rule(t, "/./", "All")},
	}

	model := build(t, provider, settings, commits, nil)

	assertEqual(t, "commits_order", model.CommitsOrder, []string{"a1"})
	assertEqual(t, "groups", groupCommits(model), map[string][]string{"All": {"a1"}})
	assertEqual(t, "tickets_order", model.TicketsOrder, []string{"FE-1"})

	if _, ok := model.Commits["b2"]; ok {
		t.Error("skipped commit b2 is in commits")
	}
}

// The model records what every rule matched and keeps the commits a skip
// dropped, with raw text and no tickets or groups.
func TestRoutingRecordIsInTheModel(t *testing.T) {
	const base = "https://github.com/acme/widgets"

	merge := mkCommit("b2", "Merge branch 'FE-2' (#7)")
	settings := notes.Settings{
		Jira:          &notes.Jira{TicketSubject: jiraKeys},
		GithubBaseURL: base,
		Rules: []routing.Rule{
			{
				ID: "skip_merges", Name: "skip_merges", When: when(t, "subject", "/^merge/i"),
				Actions: []routing.Action{{Kind: routing.Skip}, {Kind: routing.Break}},
			},
			{ID: "routing[1]", When: when(t, "subject", "/^feat/i"), Actions: addTo("Features")},
			{ID: "routing[2]", When: when(t, "subject", "/^never/"), Actions: addTo("Never")},
		},
	}
	provider := &fakeProvider{issues: []issue.Issue{mkIssue("FE-2", "Done", day(1))}}

	model := build(t, provider, settings, []commit.Commit{mkCommit("a1", "feat: x"), merge, mkCommit("c3", "chore: y")}, nil)

	assertEqual(t, "skipped_commits_order", model.SkippedCommitsOrder, []string{"b2"})
	assertEqual(t, "skipped_commits", model.SkippedCommits, map[string]notes.SkippedCommit{
		"b2": {
			Hash: "b2", ShortHash: "b2", URL: base + "/commit/b2",
			Topic: merge.Topic, Body: merge.Message, Authors: []string{"Jane"},
			RoutedBy:        []notes.RoutingStep{{Rule: "skip_merges", AddedGroups: []string{}, AddedTags: []string{}, AddedFailures: []string{}, Stopped: true}},
			ShippedEvidence: []notes.ShippedEvidence{},
		},
	})

	assertEqual(t, "rules_order", model.RulesOrder, []string{"skip_merges", "routing[1]", "routing[2]"})
	assertEqual(t, "rules", model.Rules, map[string]notes.Rule{
		"skip_merges": {
			ID: "skip_merges", Name: "skip_merges", Index: 0,
			Actions: []notes.RuleAction{{Kind: "skip"}, {Kind: "break"}},
			Commits: []string{}, SkippedCommits: []string{"b2"},
		},
		"routing[1]": {
			ID: "routing[1]", Index: 1, Actions: []notes.RuleAction{{Kind: "add_group", Group: "Features"}},
			Commits: []string{"a1"}, SkippedCommits: []string{},
		},
		"routing[2]": {
			ID: "routing[2]", Index: 2, Actions: []notes.RuleAction{{Kind: "add_group", Group: "Never"}},
			Commits: []string{}, SkippedCommits: []string{},
		},
	})

	assertEqual(t, "commits.a1.routed_by", model.Commits["a1"].RoutedBy,
		[]notes.RoutingStep{{Rule: "routing[1]", AddedGroups: []string{"Features"}, AddedTags: []string{}, AddedFailures: []string{}}})
	assertEqual(t, "commits.c3.routed_by", model.Commits["c3"].RoutedBy, []notes.RoutingStep{})
	// A ticket only a skipped commit carries is in the range, so not missing,
	// and the skipped commit does not list it.
	assertEqual(t, "tickets", model.Tickets, map[string]notes.Ticket{})
}

// A commit lists the tags its rules added, and each of its tickets lists the
// tags of all its commits once each, in the order its commits first carry them.
func TestTagsReachCommitsAndTickets(t *testing.T) {
	tag := func(name string) routing.Action { return routing.Action{Kind: routing.Tag, Tag: name} }
	settings := notes.Settings{
		Jira: &notes.Jira{TicketSubject: jiraKeys},
		Rules: []routing.Rule{
			{ID: "routing[0]", When: when(t, "subject", "/ui/"), Actions: []routing.Action{tag("ui")}},
			{ID: "routing[1]", When: when(t, "subject", "/api/"), Actions: []routing.Action{tag("breaking"), tag("ui")}},
		},
	}
	provider := &fakeProvider{issues: []issue.Issue{mkIssue("FE-1", "Done", day(1))}}
	commits := []commit.Commit{mkCommit("a1", "FE-1: ui tweak"), mkCommit("b2", "FE-1: drop api"), mkCommit("c3", "FE-1: x")}

	model := build(t, provider, settings, commits, nil)

	assertEqual(t, "commits.a1.tags", model.Commits["a1"].Tags, []string{"ui"})
	assertEqual(t, "commits.b2.tags", model.Commits["b2"].Tags, []string{"breaking", "ui"})
	assertEqual(t, "commits.c3.tags", model.Commits["c3"].Tags, []string{})
	assertEqual(t, "tickets.FE-1.tags", model.Tickets["FE-1"].Tags, []string{"ui", "breaking"})
	assertEqual(t, "commits.b2.routed_by", model.Commits["b2"].RoutedBy, []notes.RoutingStep{
		{Rule: "routing[1]", AddedGroups: []string{}, AddedTags: []string{"breaking", "ui"}, AddedFailures: []string{}},
	})
	assertEqual(t, "rules.routing[1].actions", model.Rules["routing[1]"].Actions, []notes.RuleAction{
		{Kind: "tag", Tag: "breaking"}, {Kind: "tag", Tag: "ui"},
	})
}

// Each piece of evidence says where the commit it names is: kept, skipped, or
// on the shipped ref outside the range.
func TestShippedEvidenceLocations(t *testing.T) {
	const base = "https://github.com/acme/widgets"

	kept := mkCommit("a1", "fix: x")
	kept.ShippedEvidence = []commit.ShippedEvidence{
		{Method: commit.ShippedRefTrailer, Hash: "ffff0000", ShortHash: "ffff000", Ref: "origin/main"},
		{Method: commit.ShippedRefTrailer, Hash: "c3", ShortHash: "c3", Ref: "origin/main"},
		{Method: commit.PatchID, Hash: "b2", ShortHash: "b2"},
	}
	skipped := mkCommit("b2", "skip me")
	skipped.ShippedEvidence = []commit.ShippedEvidence{{Method: commit.PatchID, Hash: "a1", ShortHash: "a1"}}

	settings := notes.Settings{
		GithubBaseURL: base,
		Rules:         []routing.Rule{skipRule(t, "/^skip/")},
	}

	model := build(t, nil, settings, []commit.Commit{kept, skipped, mkCommit("c3", "chore: z")}, nil)

	assertEqual(t, "commits.a1.already_shipped", model.Commits["a1"].AlreadyShipped, true)
	assertEqual(t, "commits.a1.shipped_evidence", model.Commits["a1"].ShippedEvidence, []notes.ShippedEvidence{
		{
			Method: commit.ShippedRefTrailer, Hash: "ffff0000", ShortHash: "ffff000", URL: base + "/commit/ffff0000",
			Location: notes.OnShippedRef, Ref: "origin/main",
		},
		{
			Method: commit.ShippedRefTrailer, Hash: "c3", ShortHash: "c3", URL: base + "/commit/c3",
			Location: notes.InCommits, Ref: "origin/main",
		},
		{
			Method: commit.PatchID, Hash: "b2", ShortHash: "b2", URL: base + "/commit/b2",
			Location: notes.InSkippedCommits,
		},
	})
	assertEqual(t, "skipped_commits.b2.shipped_evidence", model.SkippedCommits["b2"].ShippedEvidence,
		[]notes.ShippedEvidence{{
			Method: commit.PatchID, Hash: "a1", ShortHash: "a1", URL: base + "/commit/a1", Location: notes.InCommits,
		}})
	assertEqual(t, "skipped_commits.b2.already_shipped", model.SkippedCommits["b2"].AlreadyShipped, true)
	assertEqual(t, "commits.c3.already_shipped", model.Commits["c3"].AlreadyShipped, false)
	assertEqual(t, "commits.c3.shipped_evidence", model.Commits["c3"].ShippedEvidence, []notes.ShippedEvidence{})
}

// The run record passes through as given, and an empty range still writes
// every map and list.
func TestEmptyRangeKeepsTheRunAndEveryList(t *testing.T) {
	run := notes.Run{
		RangeStart: notes.RangeStart{Ref: "v1.0.0", Hash: "aaaa", Source: notes.RangeStartFromNewestTag},
		RangeEnd:   notes.RangeEnd{Ref: "HEAD", Hash: "aaaa"},
		ShippedRef: notes.ShippedRef{Source: notes.ShippedRefNone},
	}
	settings := notes.Settings{Run: run, Rules: []routing.Rule{{ID: "routing[0]", Actions: addTo("All")}}}

	model := build(t, nil, settings, nil, nil)

	run.Workdirs = []string{}
	assertEqual(t, "run", model.Run, run)
	assertEqual(t, "skipped_commits", model.SkippedCommits, map[string]notes.SkippedCommit{})
	assertEqual(t, "skipped_commits_order", model.SkippedCommitsOrder, []string{})
	assertEqual(t, "rules.routing[0].commits", model.Rules["routing[0]"].Commits, []string{})
	assertEqual(t, "rules_order", model.RulesOrder, []string{"routing[0]"})
}

// A commit outside the selected folders is counted and can be evidence, but it
// is in no map and carries no ticket.
func TestFilteredOutCommitsAreOnlyCounted(t *testing.T) {
	selected := mkCommit("a1", "FE-1: x")
	selected.ShippedEvidence = []commit.ShippedEvidence{{Method: commit.XTrailer, Hash: "b2", ShortHash: "b2"}}
	filteredOut := mkCommit("b2", "FE-2: y")
	filteredOut.FilteredOut = true

	provider := &fakeProvider{issues: []issue.Issue{mkIssue("FE-1", "Done", day(1)), mkIssue("FE-2", "Done", day(2))}}
	reporter := &warnRecorder{}
	settings := notes.Settings{
		Jira: &notes.Jira{Issues: provider, TicketSubject: jiraKeys},
		Run:  notes.Run{Workdirs: []string{"backend"}},

		FailOn: []notes.GateCheck{notes.GateMissingTickets},
	}

	model, err := notes.NewBuilder(nil, reporter, settings).
		Build(t.Context(), []commit.Commit{selected, filteredOut, filteredOut}, []string{"FE-1", "FE-2"})
	if err != nil {
		t.Fatal(err)
	}

	assertEqual(t, "run", model.Run, notes.Run{
		Workdirs: []string{"backend"}, CommitsInRange: 3, CommitsFilteredOut: 2, CommitsSelected: 1,
	})
	assertEqual(t, "commits_order", model.CommitsOrder, []string{"a1"})
	assertEqual(t, "skipped_commits_order", model.SkippedCommitsOrder, []string{})
	assertEqual(t, "missing_tickets", model.MissingTickets, []string{"FE-2"})
	assertEqual(t, "gate_failures", model.GateFailures, []notes.GateFailure{{
		Check:  notes.GateMissingTickets,
		Reason: "ticket is in the Jira filter but no commit in the selected folders carries it", Ticket: "FE-2",
	}})
	assertEqual(t, "evidence location", model.Commits["a1"].ShippedEvidence[0].Location, notes.InFilteredOut)
	assertEqual(t, "report", reporter.dims, []string{
		"   Commits: 3 in the range, 2 filtered out (no change in the selected folders), 1 for the release notes",
	})
}

// Without a folder nothing is filtered out, so there is nothing to report.
func TestNoWorkdirsReportsNothing(t *testing.T) {
	reporter := &warnRecorder{}

	model, err := notes.NewBuilder(nil, reporter, notes.Settings{}).
		Build(t.Context(), []commit.Commit{mkCommit("a1", "feat: x")}, nil)
	if err != nil {
		t.Fatal(err)
	}

	assertEqual(t, "run", model.Run, notes.Run{Workdirs: []string{}, CommitsInRange: 1, CommitsSelected: 1})
	assertEqual(t, "report", reporter.dims, []string(nil))
}

func TestBodyRegexLinksASecondTicket(t *testing.T) {
	c := mkCommit("a1", "FE-1: fix")
	c.Message = "FE-1: fix\n\nAlso refs fe-2 and refs FE-1."
	provider := &fakeProvider{issues: []issue.Issue{mkIssue("FE-1", "Done", day(1)), mkIssue("FE-2", "Done", day(2))}}
	settings := notes.Settings{Jira: &notes.Jira{TicketSubject: jiraKeys, TicketBody: mustRegex(t, "/refs ([a-z]+-[0-9]+)/i")}}

	model := build(t, provider, settings, []commit.Commit{c}, nil)

	assertEqual(t, "commits.a1.tickets", model.Commits["a1"].Tickets, []string{"FE-1", "FE-2"})
	assertEqual(t, "tickets.FE-2.commits", model.Tickets["FE-2"].Commits, []string{"a1"})
}

func TestRoutingSeesTicketStatusesAndAlreadyShipped(t *testing.T) {
	shipped := mkCommit("b2", "FE-2: picked")
	shipped.ShippedEvidence = []commit.ShippedEvidence{{Method: commit.PatchID, Hash: "c3", ShortHash: "c3"}}
	provider := &fakeProvider{issues: []issue.Issue{mkIssue("FE-1", "In Review", day(1)), mkIssue("FE-2", "Done", day(2))}}
	settings := notes.Settings{
		Jira: &notes.Jira{TicketSubject: jiraKeys},
		Rules: []routing.Rule{
			{
				When:    when(t, "already_shipped", true),
				Actions: []routing.Action{{Kind: routing.AddGroup, Group: "Shipped"}, {Kind: routing.Break}},
			},
			{When: when(t, "ticket_status_label", "/^in review/i"), Actions: addTo("Review")},
		},
	}

	model := build(t, provider, settings, []commit.Commit{mkCommit("a1", "FE-1: x"), shipped}, nil)

	assertEqual(t, "groups", groupCommits(model), map[string][]string{"Review": {"a1"}, "Shipped": {"b2"}})
}

func TestRoutingSeesTicketTitles(t *testing.T) {
	hotfix := mkIssue("FE-1", "Done", day(1))
	hotfix.Title = "Hotfix: login crash"
	provider := &fakeProvider{issues: []issue.Issue{hotfix, mkIssue("FE-2", "Done", day(2))}}
	settings := notes.Settings{
		Jira:  &notes.Jira{TicketSubject: jiraKeys},
		Rules: []routing.Rule{{When: when(t, "ticket_title", "/^hotfix/i"), Actions: addTo("Hotfixes")}},
	}

	model := build(t, provider, settings, []commit.Commit{mkCommit("a1", "FE-1: x"), mkCommit("b2", "FE-2: y")}, nil)

	assertEqual(t, "groups", groupCommits(model), map[string][]string{"Hotfixes": {"a1"}})
}

// A ticket Jira did not return still has the project its key names, so it
// routes the same way the notes show it.
func TestRoutingSeesTheProjectOfAnUnreturnedTicket(t *testing.T) {
	settings := notes.Settings{
		Jira:  &notes.Jira{TicketSubject: jiraKeys},
		Rules: []routing.Rule{{When: when(t, "ticket_project_code", "/^FE$/"), Actions: addTo("Frontend")}},
	}

	model := build(t, &fakeProvider{}, settings, []commit.Commit{mkCommit("a1", "FE-12: x"), mkCommit("b2", "BE-1: y")}, nil)

	assertEqual(t, "groups", groupCommits(model), map[string][]string{"Frontend": {"a1"}})
}

// Routing sees each ticket's own project title, while a project's title in
// the notes comes from its first ticket in tickets_order. A ticket Jira did not
// return sorts last, so the returned ticket names the project.
func TestProjectTitleComesFromItsFirstTicketWhileRoutingSeesEachTicketsOwn(t *testing.T) {
	returned := mkIssue("FE-2", "Done", day(1))
	returned.ProjectName = "Frontend"
	settings := notes.Settings{
		Jira:  &notes.Jira{TicketSubject: jiraKeys},
		Rules: []routing.Rule{{When: when(t, "ticket_project_name", "/^FE$/"), Actions: addTo("Bare key")}},
	}
	commits := []commit.Commit{mkCommit("a1", "FE-1: not returned"), mkCommit("b2", "FE-2: returned")}

	model := build(t, &fakeProvider{issues: []issue.Issue{returned}}, settings, commits, nil)

	assertEqual(t, "groups", groupCommits(model), map[string][]string{"Bare key": {"a1"}})
	assertEqual(t, "projects.FE.title", model.Projects["FE"].Title, "Frontend")
}

// A custom ticket pattern may find a key with no dash; that key is its own project.
func TestKeyWithNoDashIsItsOwnProject(t *testing.T) {
	settings := notes.Settings{Jira: &notes.Jira{TicketSubject: regexp.MustCompile(`^HOTFIX`)}}

	model := build(t, &fakeProvider{}, settings, []commit.Commit{mkCommit("a1", "HOTFIX: x")}, nil)

	assertEqual(t, "tickets.HOTFIX.project", model.Tickets["HOTFIX"].Project, "HOTFIX")
}

func TestRoutingSeesTheConfiguredProjectName(t *testing.T) {
	settings := notes.Settings{
		Jira:  &notes.Jira{TicketSubject: jiraKeys, Projects: []notes.ProjectName{{Key: "FE", Title: "Consumer"}}},
		Rules: []routing.Rule{{When: when(t, "ticket_project_name", "/^Consumer$/"), Actions: addTo("Consumer")}},
	}

	model := build(t, &fakeProvider{}, settings, []commit.Commit{mkCommit("a1", "FE-12: x"), mkCommit("b2", "BE-1: y")}, nil)

	assertEqual(t, "groups", groupCommits(model), map[string][]string{"Consumer": {"a1"}})
}

// Covers the revert example: and + not over the subject.
func TestRoutingCombinesConditions(t *testing.T) {
	settings := notes.Settings{Rules: []routing.Rule{{
		When:    routing.All{when(t, "subject", `/^revert\b/i`), routing.Not{Of: when(t, "subject", `/^reapply\b/i`)}},
		Actions: addTo("Reverted"),
	}}}

	model := build(t, &fakeProvider{}, settings, []commit.Commit{mkCommit("a1", "revert: x"), mkCommit("b2", "reapply: y")}, nil)

	assertEqual(t, "groups", groupCommits(model), map[string][]string{"Reverted": {"a1"}})
}

// groupCommits maps each group name to its commits' hashes.
func groupCommits(model notes.ReleaseNotes) map[string][]string {
	byGroup := map[string][]string{}
	for name, group := range model.Groups {
		byGroup[name] = group.Commits
	}

	return byGroup
}

func TestGroupIndexesItsTicketsWithOnlyItsOwnCommits(t *testing.T) {
	commits := []commit.Commit{
		mkCommit("a1", "FE-2: feat: one"), mkCommit("b2", "FE-1: feat: two"), mkCommit("c3", "chore: no ticket"),
		mkCommit("d4", "FE-2: fix: three"), mkCommit("e5", "FE-2: feat: four"),
	}
	provider := &fakeProvider{issues: []issue.Issue{mkIssue("FE-1", "Done", day(1)), mkIssue("FE-2", "Done", day(2))}}
	settings := notes.Settings{
		Jira:  &notes.Jira{TicketSubject: mustRegex(t, "/^[a-z]+-[0-9]+/i")},
		Rules: []routing.Rule{rule(t, "/feat/", "Features"), rule(t, "/fix|chore/", "Fixes")},
	}

	model := build(t, provider, settings, commits, nil)

	features := model.Groups["Features"]
	assertEqual(t, "Features.commits", features.Commits, []string{"a1", "b2", "e5"})
	assertEqual(t, "Features.tickets", features.Tickets, map[string][]string{"FE-1": {"b2"}, "FE-2": {"a1", "e5"}})
	// Ticket order follows tickets_order (oldest ticket first), like the top level.
	assertEqual(t, "Features.tickets_order", features.TicketsOrder, []string{"FE-1", "FE-2"})

	fixes := model.Groups["Fixes"]
	assertEqual(t, "Fixes.tickets", fixes.Tickets, map[string][]string{"FE-2": {"d4"}})
	assertEqual(t, "Fixes.tickets_order", fixes.TicketsOrder, []string{"FE-2"})
	assertEqual(t, "Fixes.commits", fixes.Commits, []string{"c3", "d4"})
}

func TestUngroupedListsCommitsInNoGroup(t *testing.T) {
	commits := []commit.Commit{mkCommit("a1", "chore: x"), mkCommit("b2", "feat: y"), mkCommit("c3", "docs: z")}
	settings := notes.Settings{Rules: []routing.Rule{rule(t, "/^feat/", "Features")}}

	model := build(t, &fakeProvider{}, settings, commits, nil)

	assertEqual(t, "ungrouped", model.Ungrouped, []string{"a1", "c3"})
}

func TestLinksAndGenerationTimeAreInTheModel(t *testing.T) {
	commits := []commit.Commit{mkCommit("a1", "FE-1: add login (#7) and (#12)")}
	provider := &fakeProvider{issues: []issue.Issue{mkIssue("FE-1", "Done", day(1)), mkIssue("FE-9", "To Do", day(2))}}
	generated := time.Date(2026, 12, 8, 10, 30, 0, 0, time.UTC)
	settings := notes.Settings{
		Jira:          &notes.Jira{TicketSubject: jiraKeys, BaseURL: "https://acme.atlassian.net/jira"},
		GithubBaseURL: "https://github.com/acme/widgets",
		GeneratedAt:   generated,
	}

	model := build(t, provider, settings, commits, []string{"FE-1", "FE-9"})

	assertEqual(t, "generated_at", model.GeneratedAt, "2026-12-08T10:30:00Z")
	assertEqual(t, "repository_url", model.RepositoryURL, "https://github.com/acme/widgets")
	assertEqual(t, "commit url", model.Commits["a1"].URL, "https://github.com/acme/widgets/commit/a1")
	assertEqual(t, "pull requests", model.Commits["a1"].PullRequests, []notes.PullRequest{
		{Number: 7, URL: "https://github.com/acme/widgets/pull/7"},
		{Number: 12, URL: "https://github.com/acme/widgets/pull/12"},
	})
	// The browse URL keeps only the Jira site's scheme and host.
	assertEqual(t, "ticket url", model.Tickets["FE-1"].URL, "https://acme.atlassian.net/browse/FE-1")
	assertEqual(t, "missing ticket url", model.Tickets["FE-9"].URL, "https://acme.atlassian.net/browse/FE-9")
}

func TestLinksAreEmptyWhenTheSitesAreUnknown(t *testing.T) {
	provider := &fakeProvider{issues: []issue.Issue{mkIssue("FE-1", "Done", day(1))}}

	model := build(t, provider, notes.Settings{Jira: &notes.Jira{TicketSubject: jiraKeys}}, []commit.Commit{mkCommit("a1", "FE-1: x (#7)")}, nil)

	assertEqual(t, "generated_at", model.GeneratedAt, "")
	assertEqual(t, "repository_url", model.RepositoryURL, "")
	assertEqual(t, "commit url", model.Commits["a1"].URL, "")
	assertEqual(t, "pull requests", model.Commits["a1"].PullRequests, []notes.PullRequest{{Number: 7, URL: ""}})
	assertEqual(t, "ticket url", model.Tickets["FE-1"].URL, "")
}

func TestUngroupedCommitHasEmptyGroups(t *testing.T) {
	model := build(t, &fakeProvider{}, notes.Settings{}, []commit.Commit{mkCommit("a1", "chore: x")}, nil)

	out, err := json.Marshal(model.Commits["a1"])
	if err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(string(out), `"groups":[]`) || !strings.Contains(string(out), `"tickets":[]`) {
		t.Errorf("JSON = %s, want empty groups and tickets lists", out)
	}
}

func TestWarnsWhenFilterMatchesNothing(t *testing.T) {
	jiraOn := &notes.Jira{Issues: &fakeProvider{}, TicketSubject: jiraKeys}
	tests := []struct {
		name     string
		jira     *notes.Jira
		filter   []string
		wantWarn bool
	}{
		{name: "empty filter with Jira on", jira: jiraOn, filter: []string{}, wantWarn: true},
		{name: "no filter", jira: jiraOn, filter: nil, wantWarn: false},
		{name: "empty filter with Jira off", jira: nil, filter: []string{}, wantWarn: false},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			reporter := &warnRecorder{}

			_, err := notes.NewBuilder(nil, reporter, notes.Settings{Jira: test.jira}).
				Build(context.Background(), []commit.Commit{mkCommit("a1", "FE-1: x")}, test.filter)
			if err != nil {
				t.Fatal(err)
			}

			warnings := strings.Join(reporter.warns, "\n")
			if strings.Contains(warnings, "credentials") {
				t.Errorf("credential advice belongs to the Jira client, got: %v", reporter.warns)
			}

			warned := strings.Contains(warnings, "match_filter: false")
			if warned != test.wantWarn {
				t.Errorf("warned about match_filter = %v, want %v (warnings: %v)", warned, test.wantWarn, reporter.warns)
			}
		})
	}
}

func TestProviderErrorIsReturned(t *testing.T) {
	jira := &notes.Jira{Issues: &fakeProvider{err: errors.New("boom")}, TicketSubject: jiraKeys}

	_, err := notes.NewBuilder(nil, &warnRecorder{}, notes.Settings{Jira: jira}).
		Build(context.Background(), []commit.Commit{mkCommit("a1", "FE-1: x")}, nil)
	if err == nil || err.Error() != "boom" {
		t.Errorf("err = %v, want boom", err)
	}
}

// A fail action's commit is kept even when a later action skips it, and the
// gate failures list the rule failures commit by commit, then the Ungrouped
// commits, then the missing tickets.
func TestGateFailures(t *testing.T) {
	fail := func(reason string) routing.Action { return routing.Action{Kind: routing.Fail, Reason: reason} }
	settings := notes.Settings{
		Jira:   &notes.Jira{TicketSubject: jiraKeys},
		FailOn: []notes.GateCheck{notes.GateUngrouped, notes.GateMissingTickets},
		Rules: []routing.Rule{
			{ID: "routing[0]", When: when(t, "subject", "/wip/"), Actions: []routing.Action{fail("wip"), {Kind: routing.Skip}}},
			{ID: "routing[1]", When: when(t, "subject", "/^FE-1/"), Actions: []routing.Action{fail("late"), fail("wip")}},
			{ID: "routing[2]", When: when(t, "subject", "/feat/"), Actions: addTo("Features")},
			{ID: "routing[3]", When: when(t, "subject", "/merge/"), Actions: []routing.Action{{Kind: routing.Skip}}},
		},
	}
	provider := &fakeProvider{issues: []issue.Issue{mkIssue("FE-1", "Done", day(1)), mkIssue("FE-9", "To Do", day(9))}}
	commits := []commit.Commit{
		mkCommit("a1", "FE-1: feat x"), mkCommit("b2", "wip y"), mkCommit("c3", "merge z"), mkCommit("d4", "feat w"),
	}

	model := build(t, provider, settings, commits, []string{"FE-1", "FE-9"})

	assertEqual(t, "commits_order", model.CommitsOrder, []string{"a1", "b2", "d4"})
	assertEqual(t, "skipped_commits_order", model.SkippedCommitsOrder, []string{"c3"})
	assertEqual(t, "commits.b2.routed_by", model.Commits["b2"].RoutedBy, []notes.RoutingStep{
		{Rule: "routing[0]", AddedGroups: []string{}, AddedTags: []string{}, AddedFailures: []string{"wip"}, Stopped: true},
	})
	assertEqual(t, "gate_failures", model.GateFailures, []notes.GateFailure{
		{Check: notes.GateRule, Reason: "late", Commit: "a1"},
		{Check: notes.GateRule, Reason: "wip", Commit: "a1"},
		{Check: notes.GateRule, Reason: "wip", Commit: "b2"},
		{Check: notes.GateUngrouped, Reason: "commit is in no group", Commit: "b2"},
		{Check: notes.GateMissingTickets, Reason: "ticket is in the Jira filter but no commit in the range carries it", Ticket: "FE-9"},
	})
}

// With no fail action matching and no fail_on, the gate passes.
func TestGatePassesWithoutFailures(t *testing.T) {
	model := build(t, &fakeProvider{}, notes.Settings{}, []commit.Commit{mkCommit("a1", "x")}, nil)

	assertEqual(t, "gate_failures", model.GateFailures, []notes.GateFailure{})
}
