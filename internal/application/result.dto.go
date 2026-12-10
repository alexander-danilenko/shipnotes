package application

import "github.com/alexander-danilenko/shipnotes/internal/domain/notes"

// Result reports what happened, so the caller can print a friendly summary
// and pick the exit code.
type Result struct {
	CommitCount int
	OutputPath  string
	// Notes is the model that was written. Its GateFailures, when any, mean
	// the release gate failed; the commits and tickets they name are in it.
	Notes notes.ReleaseNotes
}
