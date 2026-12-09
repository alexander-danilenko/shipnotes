package routing_test

import (
	"slices"
	"testing"

	"github.com/alexander-danilenko/shipnotes/internal/domain/routing"
)

func addGroup(name string) routing.Action {
	return routing.Action{Kind: routing.AddGroup, Group: name}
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
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := routing.Classify(tc.rules, routing.Commit{Subject: "feat: x"})

			if got.Skipped != tc.want.Skipped || !slices.Equal(got.Groups, tc.want.Groups) {
				t.Errorf("Classify = %+v, want %+v", got, tc.want)
			}
		})
	}
}
