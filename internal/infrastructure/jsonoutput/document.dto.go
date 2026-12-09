package jsonoutput

import (
	"github.com/alexander-danilenko/shipnotes/internal/domain/notes"
)

// document is the written JSON: "$schema" first, then the model's own keys.
// The embedded struct's fields are flattened into the same object. JSON keys
// follow field order, so the embedded field must come second.
type document struct {
	Schema             string `json:"$schema"`
	notes.ReleaseNotes        //nolint:embeddedstructfieldcheck // "$schema" must be the first key.
}
