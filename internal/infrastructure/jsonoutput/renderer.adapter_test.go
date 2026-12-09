package jsonoutput_test

import (
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/alexander-danilenko/shipnotes/internal/domain/notes"
	"github.com/alexander-danilenko/shipnotes/internal/infrastructure/jsonoutput"
)

// update, when set with `go test ./internal/infrastructure/jsonoutput -update`,
// rewrites the .json.golden files instead of comparing against them.
var update = flag.Bool("update", false, "rewrite golden files instead of comparing")

// testSchemaURL stands in for the versioned schema URL the cli passes.
const testSchemaURL = "https://example.com/shipnotes-output.schema.json"

// TestRenderMatchesGolden renders the model of every fixture in testdata/cases
// and asserts the JSON matches its .json.golden file byte for byte, and that the
// JSON reads back into the same model.
func TestRenderMatchesGolden(t *testing.T) {
	paths, err := filepath.Glob(filepath.Join("..", "..", "..", "testdata", "cases", "*.json"))
	if err != nil {
		t.Fatalf("list cases: %v", err)
	}

	for _, path := range paths {
		name := strings.TrimSuffix(filepath.Base(path), ".json")

		t.Run(name, func(t *testing.T) {
			raw, err := os.ReadFile(path)
			if err != nil {
				t.Fatalf("read case: %v", err)
			}

			var c struct {
				Notes notes.ReleaseNotes `json:"notes"`
			}
			if err := json.Unmarshal(raw, &c); err != nil {
				t.Fatalf("decode case: %v", err)
			}

			got, err := jsonoutput.New(testSchemaURL).Render(c.Notes)
			if err != nil {
				t.Fatalf("render: %v", err)
			}

			var back notes.ReleaseNotes
			if err := json.Unmarshal([]byte(got), &back); err != nil {
				t.Fatalf("output is not valid JSON: %v", err)
			}

			if !reflect.DeepEqual(back, c.Notes) {
				t.Errorf("JSON does not read back into the same model:\n%s", got)
			}

			goldenPath := filepath.Join("..", "..", "..", "testdata", "golden", name+".json.golden")

			if *update {
				if err := os.WriteFile(goldenPath, []byte(got), 0o600); err != nil {
					t.Fatalf("write golden: %v", err)
				}

				return
			}

			want, err := os.ReadFile(goldenPath)
			if err != nil {
				t.Fatalf("read golden: %v", err)
			}

			if got != string(want) {
				t.Errorf("JSON does not match golden (run: go test ./internal/infrastructure/jsonoutput -update)"+
					"\n--- got ---\n%s\n--- want ---\n%s", got, want)
			}
		})
	}
}
