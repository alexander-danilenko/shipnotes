package routing_test

import (
	"reflect"
	"slices"
	"testing"

	"github.com/alexander-danilenko/shipnotes/internal/domain/routing"
)

func addGroup(name string) routing.Action {
	return routing.Action{Kind: routing.AddGroup, Group: name}
}

func tag(name string) routing.Action {
	return routing.Action{Kind: routing.Tag, Tag: name}
}

func fail(reason string) routing.Action {
	return routing.Action{Kind: routing.Fail, Reason: reason}
}

var (
	skip      = routing.Action{Kind: routing.Skip}
	breakRule = routing.Action{Kind: routing.Break}
)

func TestClassify(t *testing.T) {
	cases := []struct {
		name  string
		rules []routing.Rule
		want  routing.Result
	}{
		{
			name:  "a rule with no condition matches every commit",
			rules: []routing.Rule{{Actions: []routing.Action{addGroup("All")}}},
			want:  routing.Result{Groups: []string{"All"}},
		},
		{
			name:  "a rule whose condition does not hold adds nothing",
			rules: []routing.Rule{{When: no, Actions: []routing.Action{addGroup("Never")}}},
			want:  routing.Result{},
		},
		{
			name: "two matching rules without break add both groups in rule order",
			rules: []routing.Rule{
				{When: yes, Actions: []routing.Action{addGroup("First")}},
				{When: yes, Actions: []routing.Action{addGroup("Second")}},
			},
			want: routing.Result{Groups: []string{"First", "Second"}},
		},
		{
			name: "skip in the second rule drops the commit the first rule grouped",
			rules: []routing.Rule{
				{When: yes, Actions: []routing.Action{addGroup("First")}},
				{When: yes, Actions: []routing.Action{skip}},
			},
			want: routing.Result{Skipped: true},
		},
		{
			name: "break stops later rules but keeps the current rule's remaining actions",
			rules: []routing.Rule{
				{When: yes, Actions: []routing.Action{breakRule, addGroup("Same rule")}},
				{When: yes, Actions: []routing.Action{addGroup("Later rule")}},
			},
			want: routing.Result{Groups: []string{"Same rule"}},
		},
		{
			name: "the same group added twice appears once, in first-added order",
			rules: []routing.Rule{
				{When: yes, Actions: []routing.Action{addGroup("A"), addGroup("B")}},
				{When: yes, Actions: []routing.Action{addGroup("A")}},
			},
			want: routing.Result{Groups: []string{"A", "B"}},
		},
		{
			name: "tags collect across rules, once each, in first-added order, beside the groups",
			rules: []routing.Rule{
				{When: yes, Actions: []routing.Action{tag("ui"), addGroup("A"), tag("breaking")}},
				{When: yes, Actions: []routing.Action{tag("ui"), tag("security")}},
			},
			want: routing.Result{Groups: []string{"A"}, Tags: []string{"ui", "breaking", "security"}},
		},
		{
			name: "skip drops the tags an earlier rule added",
			rules: []routing.Rule{
				{When: yes, Actions: []routing.Action{tag("ui")}},
				{When: yes, Actions: []routing.Action{skip}},
			},
			want: routing.Result{Skipped: true},
		},
		{
			name: "fail records its reason and does not stop the rules",
			rules: []routing.Rule{
				{When: yes, Actions: []routing.Action{fail("not in filter")}},
				{When: yes, Actions: []routing.Action{addGroup("A")}},
			},
			want: routing.Result{Groups: []string{"A"}, Failures: []string{"not in filter"}},
		},
		{
			name: "a failure recorded before skip is kept",
			rules: []routing.Rule{
				{When: yes, Actions: []routing.Action{addGroup("A"), fail("x"), skip}},
			},
			want: routing.Result{Skipped: true, Failures: []string{"x"}},
		},
		{
			name:  "skip before fail returns at once, so the commit never fails",
			rules: []routing.Rule{{When: yes, Actions: []routing.Action{skip, fail("x")}}},
			want:  routing.Result{Skipped: true},
		},
		{
			name: "fail with break records the failure and stops later rules",
			rules: []routing.Rule{
				{When: yes, Actions: []routing.Action{fail("x"), breakRule}},
				{When: yes, Actions: []routing.Action{fail("y")}},
			},
			want: routing.Result{Failures: []string{"x"}},
		},
		{
			name: "the same reason from several rules is recorded once",
			rules: []routing.Rule{
				{When: yes, Actions: []routing.Action{fail("x")}},
				{When: yes, Actions: []routing.Action{fail("y"), fail("x")}},
			},
			want: routing.Result{Failures: []string{"x", "y"}},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := routing.Classify(tc.rules, routing.Commit{Subject: "feat: x"})

			if got.Skipped != tc.want.Skipped || !slices.Equal(got.Groups, tc.want.Groups) ||
				!slices.Equal(got.Tags, tc.want.Tags) || !slices.Equal(got.Failures, tc.want.Failures) {
				t.Errorf("Classify = %+v, want %+v", got, tc.want)
			}
		})
	}
}

// TestClassifySteps checks the per-rule record Classify keeps: one step per
// matching rule, in order, with the groups that rule newly added and whether it
// stopped evaluation.
func TestClassifySteps(t *testing.T) {
	cases := []struct {
		name  string
		rules []routing.Rule
		want  []routing.Step
	}{
		{
			name:  "no matching rule leaves no steps",
			rules: []routing.Rule{{ID: "routing[0]", When: no, Actions: []routing.Action{addGroup("Never")}}},
			want:  []routing.Step{},
		},
		{
			name: "break stops later rules and marks its step stopped",
			rules: []routing.Rule{
				{ID: "first", When: yes, Actions: []routing.Action{addGroup("A"), breakRule}},
				{ID: "routing[1]", When: yes, Actions: []routing.Action{addGroup("B")}},
			},
			want: []routing.Step{{RuleID: "first", AddedGroups: []string{"A"}, AddedTags: []string{}, AddedFailures: []string{}, Stopped: true}},
		},
		{
			name: "skip in the middle of a rule's actions keeps the groups added before it",
			rules: []routing.Rule{
				{ID: "routing[0]", When: yes, Actions: []routing.Action{addGroup("A")}},
				{ID: "drop", When: yes, Actions: []routing.Action{addGroup("B"), skip, addGroup("C")}},
				{ID: "routing[2]", When: yes, Actions: []routing.Action{addGroup("D")}},
			},
			want: []routing.Step{
				{RuleID: "routing[0]", AddedGroups: []string{"A"}, AddedTags: []string{}, AddedFailures: []string{}},
				{RuleID: "drop", AddedGroups: []string{"B"}, AddedTags: []string{}, AddedFailures: []string{}, Stopped: true},
			},
		},
		{
			name: "a group another rule already added is not added again",
			rules: []routing.Rule{
				{ID: "routing[0]", When: yes, Actions: []routing.Action{addGroup("A")}},
				{ID: "routing[1]", Actions: []routing.Action{addGroup("A")}},
			},
			want: []routing.Step{
				{RuleID: "routing[0]", AddedGroups: []string{"A"}, AddedTags: []string{}, AddedFailures: []string{}},
				{RuleID: "routing[1]", AddedGroups: []string{}, AddedTags: []string{}, AddedFailures: []string{}},
			},
		},
		{
			name: "a tag another rule already added is not added again",
			rules: []routing.Rule{
				{ID: "routing[0]", When: yes, Actions: []routing.Action{tag("ui")}},
				{ID: "routing[1]", Actions: []routing.Action{tag("ui"), tag("breaking")}},
			},
			want: []routing.Step{
				{RuleID: "routing[0]", AddedGroups: []string{}, AddedTags: []string{"ui"}, AddedFailures: []string{}},
				{RuleID: "routing[1]", AddedGroups: []string{}, AddedTags: []string{"breaking"}, AddedFailures: []string{}},
			},
		},
		{
			name: "a failure another rule already recorded is not recorded again",
			rules: []routing.Rule{
				{ID: "routing[0]", When: yes, Actions: []routing.Action{fail("x")}},
				{ID: "routing[1]", Actions: []routing.Action{fail("x"), fail("y")}},
			},
			want: []routing.Step{
				{RuleID: "routing[0]", AddedGroups: []string{}, AddedTags: []string{}, AddedFailures: []string{"x"}},
				{RuleID: "routing[1]", AddedGroups: []string{}, AddedTags: []string{}, AddedFailures: []string{"y"}},
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := routing.Classify(tc.rules, routing.Commit{Subject: "feat: x"}).Steps

			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("Steps = %+v, want %+v", got, tc.want)
			}
		})
	}
}
