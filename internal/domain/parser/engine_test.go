package parser_test

import (
	"regexp"
	"slices"
	"testing"

	"github.com/alexander-danilenko/shipnotes/internal/domain/parser"
)

func regexes(t *testing.T, literals ...string) []*regexp.Regexp {
	t.Helper()

	out := make([]*regexp.Regexp, 0, len(literals))

	for _, literal := range literals {
		re, err := parser.ParseRegex(literal)
		if err != nil {
			t.Fatalf("ParseRegex(%q): %v", literal, err)
		}

		out = append(out, re)
	}

	return out
}

func addGroup(name string) parser.Action {
	return parser.Action{Kind: parser.AddGroup, Group: name}
}

var (
	skip      = parser.Action{Kind: parser.Skip}
	breakRule = parser.Action{Kind: parser.Break}
)

func TestClassify(t *testing.T) {
	shipped, notShipped := true, false

	cases := []struct {
		name  string
		rules []parser.Rule
		in    parser.Input
		want  parser.Result
	}{
		{
			name:  "a matching subject adds the group",
			rules: []parser.Rule{{Subject: regexes(t, "/^feat/i"), Actions: []parser.Action{addGroup("Features")}}},
			in:    parser.Input{Subject: "feat: x"},
			want:  parser.Result{Groups: []string{"Features"}},
		},
		{
			name:  "a subject that does not match adds nothing",
			rules: []parser.Rule{{Subject: regexes(t, "/^feat/i"), Actions: []parser.Action{addGroup("Features")}}},
			in:    parser.Input{Subject: "fix: y"},
			want:  parser.Result{},
		},
		{
			name: "two matching parsers without break add both groups in parser order",
			rules: []parser.Rule{
				{Subject: regexes(t, "/^feat/"), Actions: []parser.Action{addGroup("Features")}},
				{Subject: regexes(t, "/x$/"), Actions: []parser.Action{addGroup("Ends in x")}},
			},
			in:   parser.Input{Subject: "feat: x"},
			want: parser.Result{Groups: []string{"Features", "Ends in x"}},
		},
		{
			name: "break stops the later parsers",
			rules: []parser.Rule{
				{Subject: regexes(t, "/^feat/"), Actions: []parser.Action{addGroup("Features"), breakRule}},
				{Subject: regexes(t, "/x$/"), Actions: []parser.Action{addGroup("Ends in x")}},
			},
			in:   parser.Input{Subject: "feat: x"},
			want: parser.Result{Groups: []string{"Features"}},
		},
		{
			// Covers AE7.
			name: "skip on a merge commit drops it and stops the later parsers",
			rules: []parser.Rule{
				{Subject: regexes(t, "/^Merge /"), Actions: []parser.Action{skip, breakRule}},
				{Actions: []parser.Action{addGroup("Everything")}},
			},
			in:   parser.Input{Subject: "Merge branch 'main'"},
			want: parser.Result{Skipped: true},
		},
		{
			name: "skip alone also stops the later parsers and clears earlier groups",
			rules: []parser.Rule{
				{Actions: []parser.Action{addGroup("Early")}},
				{Subject: regexes(t, "/wip/"), Actions: []parser.Action{skip}},
				{Actions: []parser.Action{addGroup("Late")}},
			},
			in:   parser.Input{Subject: "wip"},
			want: parser.Result{Skipped: true},
		},
		{
			name:  "a group already collected is not added twice",
			rules: []parser.Rule{{Actions: []parser.Action{addGroup("A")}}, {Actions: []parser.Action{addGroup("A")}}},
			in:    parser.Input{Subject: "anything"},
			want:  parser.Result{Groups: []string{"A"}},
		},
		{
			name:  "a subject list matches when either pattern matches",
			rules: []parser.Rule{{Subject: regexes(t, "/^feat/", "/breaking/"), Actions: []parser.Action{addGroup("G")}}},
			in:    parser.Input{Subject: "fix: breaking change"},
			want:  parser.Result{Groups: []string{"G"}},
		},
		{
			name:  "subject_not matches when no pattern matches",
			rules: []parser.Rule{{SubjectNot: regexes(t, "/^chore/", "/^docs/"), Actions: []parser.Action{addGroup("G")}}},
			in:    parser.Input{Subject: "feat: y"},
			want:  parser.Result{Groups: []string{"G"}},
		},
		{
			name:  "subject_not fails when one pattern matches",
			rules: []parser.Rule{{SubjectNot: regexes(t, "/^chore/", "/^docs/"), Actions: []parser.Action{addGroup("G")}}},
			in:    parser.Input{Subject: "docs: y"},
			want:  parser.Result{},
		},
		{
			name:  "body matches against the commit body",
			rules: []parser.Rule{{Body: regexes(t, "/BREAKING CHANGE/"), Actions: []parser.Action{addGroup("Breaking")}}},
			in:    parser.Input{Subject: "feat: y", Body: "details\n\nBREAKING CHANGE: api"},
			want:  parser.Result{Groups: []string{"Breaking"}},
		},
		{
			name:  "body_not fails when the body matches",
			rules: []parser.Rule{{BodyNot: regexes(t, "/BREAKING CHANGE/"), Actions: []parser.Action{addGroup("G")}}},
			in:    parser.Input{Body: "BREAKING CHANGE: api"},
			want:  parser.Result{},
		},
		{
			name: "subject and ticket status on one parser must both match",
			rules: []parser.Rule{{
				Subject:      regexes(t, "/^feat/"),
				TicketStatus: regexes(t, "/^done$/i"),
				Actions:      []parser.Action{addGroup("Done features")},
			}},
			in:   parser.Input{Subject: "feat: y", TicketStatuses: []string{"In Review"}},
			want: parser.Result{},
		},
		{
			name: "subject and ticket status on one parser match together",
			rules: []parser.Rule{{
				Subject:      regexes(t, "/^feat/"),
				TicketStatus: regexes(t, "/^done$/i"),
				Actions:      []parser.Action{addGroup("Done features")},
			}},
			in:   parser.Input{Subject: "feat: y", TicketStatuses: []string{"Done"}},
			want: parser.Result{Groups: []string{"Done features"}},
		},
		{
			name:  "ticket status matches when any of several tickets matches",
			rules: []parser.Rule{{TicketStatus: regexes(t, "/^in review/i"), Actions: []parser.Action{addGroup("Review")}}},
			in:    parser.Input{TicketStatuses: []string{"Done", "In Review"}},
			want:  parser.Result{Groups: []string{"Review"}},
		},
		{
			name:  "ticket status never matches a commit without tickets",
			rules: []parser.Rule{{TicketStatus: regexes(t, "/.*/"), Actions: []parser.Action{addGroup("G")}}},
			in:    parser.Input{Subject: "chore: y"},
			want:  parser.Result{},
		},
		{
			name: "already shipped matches a flagged commit",
			rules: []parser.Rule{{
				AlreadyShipped: &shipped,
				Actions:        []parser.Action{addGroup("Already shipped")},
			}},
			in:   parser.Input{AlreadyShipped: true},
			want: parser.Result{Groups: []string{"Already shipped"}},
		},
		{
			name: "already shipped does not match an unflagged commit",
			rules: []parser.Rule{{
				AlreadyShipped: &shipped,
				Actions:        []parser.Action{addGroup("Already shipped")},
			}},
			in:   parser.Input{AlreadyShipped: false},
			want: parser.Result{},
		},
		{
			name: "already shipped false does not match a flagged commit",
			rules: []parser.Rule{{
				AlreadyShipped: &notShipped,
				Actions:        []parser.Action{addGroup("New")},
			}},
			in:   parser.Input{AlreadyShipped: true},
			want: parser.Result{},
		},
		{
			name: "ticket filter mismatch true matches a commit with a ticket outside the filter",
			rules: []parser.Rule{{
				TicketFilterMismatch: &shipped,
				Actions:              []parser.Action{addGroup("Outside Release")},
			}},
			in:   parser.Input{TicketFilterMismatch: true},
			want: parser.Result{Groups: []string{"Outside Release"}},
		},
		{
			name: "ticket filter mismatch true does not match a commit inside the filter",
			rules: []parser.Rule{{
				TicketFilterMismatch: &shipped,
				Actions:              []parser.Action{addGroup("Outside Release")},
			}},
			in:   parser.Input{TicketFilterMismatch: false},
			want: parser.Result{},
		},
		{
			name: "ticket filter mismatch false matches a commit inside the filter",
			rules: []parser.Rule{{
				TicketFilterMismatch: &notShipped,
				Actions:              []parser.Action{addGroup("Release")},
			}},
			in:   parser.Input{TicketFilterMismatch: false},
			want: parser.Result{Groups: []string{"Release"}},
		},
		{
			name:  "a parser with only actions matches every commit",
			rules: []parser.Rule{{Actions: []parser.Action{addGroup("Other")}}},
			in:    parser.Input{Subject: "anything", Body: "at all"},
			want:  parser.Result{Groups: []string{"Other"}},
		},
		{
			name:  "no parsers leaves the commit ungrouped",
			rules: nil,
			in:    parser.Input{Subject: "feat: x"},
			want:  parser.Result{},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := parser.Classify(tc.rules, tc.in)

			if got.Skipped != tc.want.Skipped || !slices.Equal(got.Groups, tc.want.Groups) {
				t.Errorf("Classify() = %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestClassifyTicketTitle(t *testing.T) {
	rules := []parser.Rule{
		{TicketTitle: regexes(t, "/hotfix/i"), Actions: []parser.Action{addGroup("Hotfixes")}},
		{TicketTitleNot: regexes(t, "/hotfix/i"), Actions: []parser.Action{addGroup("Other")}},
	}

	cases := []struct {
		name   string
		titles []string
		want   []string
	}{
		{"a matching title joins the positive group", []string{"Login", "HOTFIX: crash"}, []string{"Hotfixes"}},
		{"no matching title joins the negated group", []string{"Login"}, []string{"Other"}},
		{"no tickets matches only the negated condition", nil, []string{"Other"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := parser.Classify(rules, parser.Input{TicketTitles: tc.titles})

			if !slices.Equal(got.Groups, tc.want) {
				t.Errorf("Classify(titles %q) groups = %q, want %q", tc.titles, got.Groups, tc.want)
			}
		})
	}
}

// Covers AE6.
func TestClassifyTicketStatusNot(t *testing.T) {
	rules := []parser.Rule{{
		TicketStatusNot: regexes(t, "/^ready for release/i", "/^done/i"),
		Actions:         []parser.Action{addGroup("Not ready")},
	}}

	cases := []struct {
		name     string
		statuses []string
		want     []string
	}{
		{"one ticket in review matches", []string{"In Review"}, []string{"Not ready"}},
		{"a done ticket beside one in review does not match", []string{"Done", "In Review"}, nil},
		{"no tickets matches because no status is forbidden", nil, []string{"Not ready"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := parser.Classify(rules, parser.Input{TicketStatuses: tc.statuses})

			if !slices.Equal(got.Groups, tc.want) {
				t.Errorf("Classify(statuses %q) groups = %q, want %q", tc.statuses, got.Groups, tc.want)
			}
		})
	}
}
