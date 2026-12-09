package routing_test

import (
	"testing"

	"github.com/alexander-danilenko/shipnotes/internal/domain/routing"
)

// fixed is a condition with a set answer that counts how often it was asked.
type fixed struct {
	answer bool
	calls  *int
}

func (f fixed) Holds(routing.Commit) bool {
	if f.calls != nil {
		*f.calls++
	}

	return f.answer
}

var (
	yes = fixed{answer: true}
	no  = fixed{answer: false}
)

func TestCombinators(t *testing.T) {
	cases := []struct {
		name      string
		condition routing.Condition
		want      bool
	}{
		{"an empty All holds", routing.All{}, true},
		{"All with one false does not hold", routing.All{yes, no}, false},
		{"All with every condition true holds", routing.All{yes, yes}, true},
		{"Any with one true holds", routing.Any{no, yes}, true},
		{"Any with every condition false does not hold", routing.Any{no, no}, false},
		{"Not of true does not hold", routing.Not{Of: yes}, false},
		{"Not of a failing All holds", routing.Not{Of: routing.All{yes, no}}, true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.condition.Holds(routing.Commit{}); got != tc.want {
				t.Errorf("Holds = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestAnyStopsAtTheFirstTrue(t *testing.T) {
	calls := 0
	condition := routing.Any{fixed{answer: true, calls: &calls}, fixed{answer: true, calls: &calls}}

	if !condition.Holds(routing.Commit{}) {
		t.Fatal("Any{true, true} does not hold")
	}

	if calls != 1 {
		t.Errorf("Any asked %d conditions, want 1: it must stop at the first true", calls)
	}
}
