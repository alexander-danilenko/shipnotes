package config

import (
	"slices"
	"testing"

	"github.com/alexander-danilenko/shipnotes/internal/domain/routing"
)

// A loaded rule runs as it is: it combines and + not, as the revert example
// does, and both its actions take effect.
func TestFinalize_RoutingRuleIsReadyToRun(t *testing.T) {
	config, err := finalize(mustLoad(t, map[string]string{".shipnotes.yml": `routing:
  - and:
      - subject: /^revert\b/i
      - not: {subject: /^reapply\b/i}
    actions: [{add_group: Reverted}, {tag: revert}]
`}), nil)
	if err != nil {
		t.Fatal(err)
	}

	rules := []routing.Rule{config.Routing[0].Rule}

	got := routing.Classify(rules, routing.Commit{Subject: "revert: x"})
	if !slices.Equal(got.Groups, []string{"Reverted"}) || !slices.Equal(got.Tags, []string{"revert"}) {
		t.Errorf("revert: groups %v tags %v, want [Reverted] and [revert]", got.Groups, got.Tags)
	}

	if got := routing.Classify(rules, routing.Commit{Subject: "reapply: revert x"}); len(got.Steps) != 0 {
		t.Errorf("reapply: steps %+v, want none", got.Steps)
	}
}
