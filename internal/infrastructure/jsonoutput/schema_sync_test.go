package jsonoutput_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/alexander-danilenko/shipnotes/internal/domain/notes"
)

// TestSchema_MatchesModel checks that schema/shipnotes-output.schema.json lists
// exactly the JSON keys the model writes, and requires all of them, so the
// hand-written schema cannot drift from the output.
func TestSchema_MatchesModel(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "..", "schema", "shipnotes-output.schema.json"))
	if err != nil {
		t.Fatal(err)
	}

	type object struct {
		Properties map[string]json.RawMessage `json:"properties"`
		Required   []string                   `json:"required"`
	}

	var schema struct {
		object

		Defs map[string]object `json:"$defs"`
	}
	if err := json.Unmarshal(raw, &schema); err != nil {
		t.Fatalf("schema is not valid JSON: %v", err)
	}

	checks := []struct {
		name   string
		model  reflect.Type
		schema object
		extra  []string
	}{
		{"top level", reflect.TypeFor[notes.ReleaseNotes](), schema.object, []string{"$schema"}},
		{"commit", reflect.TypeFor[notes.Commit](), schema.Defs["commit"], nil},
		{"pull request", reflect.TypeFor[notes.PullRequest](), schema.Defs["pull_request"], nil},
		{"group", reflect.TypeFor[notes.Group](), schema.Defs["group"], nil},
		{"project", reflect.TypeFor[notes.Project](), schema.Defs["project"], nil},
		{"ticket", reflect.TypeFor[notes.Ticket](), schema.Defs["ticket"], nil},
		{"skipped commit", reflect.TypeFor[notes.SkippedCommit](), schema.Defs["skipped_commit"], nil},
		{"routing step", reflect.TypeFor[notes.RoutingStep](), schema.Defs["routing_step"], nil},
		{"shipped evidence", reflect.TypeFor[notes.ShippedEvidence](), schema.Defs["shipped_evidence"], nil},
		{"rule", reflect.TypeFor[notes.Rule](), schema.Defs["rule"], nil},
		{"rule action", reflect.TypeFor[notes.RuleAction](), schema.Defs["rule_action"], nil},
		{"run", reflect.TypeFor[notes.Run](), schema.Defs["run"], nil},
		{"range start", reflect.TypeFor[notes.RangeStart](), schema.Defs["range_start"], nil},
		{"range end", reflect.TypeFor[notes.RangeEnd](), schema.Defs["range_end"], nil},
		{"shipped ref", reflect.TypeFor[notes.ShippedRef](), schema.Defs["shipped_ref"], nil},
	}

	for _, check := range checks {
		want := append(jsonKeys(check.model), check.extra...)
		slices.Sort(want)

		got := make([]string, 0, len(check.schema.Properties))
		for key := range check.schema.Properties {
			got = append(got, key)
		}

		slices.Sort(got)

		required := slices.Sorted(slices.Values(check.schema.Required))

		if !slices.Equal(got, want) {
			t.Errorf("%s: schema properties = %v, model keys = %v", check.name, got, want)
		}

		if !slices.Equal(required, want) {
			t.Errorf("%s: schema required = %v, model keys = %v", check.name, required, want)
		}
	}
}

// jsonKeys returns the JSON key of every field of struct type t.
func jsonKeys(t reflect.Type) []string {
	keys := make([]string, 0, t.NumField())
	for field := range t.Fields() {
		name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
		keys = append(keys, name)
	}

	return keys
}
