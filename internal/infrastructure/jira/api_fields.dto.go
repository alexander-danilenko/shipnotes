package jira

import "encoding/json"

// apiFields holds the subset of issue fields the release notes use. The summary
// is the issue title; the status drives the commit status and the release
// summary; the project and creation date place the ticket in the notes.
// Created stays a string because Jira's timestamp (`2024-01-15T10:30:00.000+0000`)
// is not the RFC 3339 form encoding/json can decode into a time.Time.
type apiFields struct {
	Summary string      `json:"summary"`
	Status  *apiStatus  `json:"status"`
	Project *apiProject `json:"project"`
	Created string      `json:"created"`
	// Raw is every returned field by ID, undecoded, so the fields jira.fields
	// configures can be read whatever their shape.
	Raw map[string]json.RawMessage `json:"-"`
}

// UnmarshalJSON decodes the named fields as usual, then keeps every field in
// Raw as well.
func (f *apiFields) UnmarshalJSON(data []byte) error {
	// plain has apiFields' fields but not this method, so decoding into it does
	// not call UnmarshalJSON again.
	type plain apiFields

	var decoded plain
	if err := json.Unmarshal(data, &decoded); err != nil {
		return err
	}

	if err := json.Unmarshal(data, &decoded.Raw); err != nil {
		return err
	}

	*f = apiFields(decoded)

	return nil
}
