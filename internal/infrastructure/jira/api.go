package jira

import (
	"encoding/json"
	"time"

	"github.com/alexander-danilenko/shipnotes/internal/domain/issue"
)

// apiIssue is a single issue as Jira's API v3 returns it. The JSON tags match
// the API; any fields we do not list are ignored when decoding.
type apiIssue struct {
	Key    string    `json:"key"`
	ID     string    `json:"id"`
	Fields apiFields `json:"fields"`
}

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

// apiStatus is the workflow status of an issue (e.g. "Done").
type apiStatus struct {
	Name string `json:"name"`
}

// apiProject is the project an issue belongs to.
type apiProject struct {
	Key  string `json:"key"`
	Name string `json:"name"`
}

// apiField is one entry of Jira's field list (GET /rest/api/3/field): a system
// or custom field's ID and display name. Names are not unique; IDs are.
type apiField struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// searchResponse is the slice of Jira's response we care about. The /search/jql
// endpoint paginates with an opaque nextPageToken (it ignores the older startAt
// parameter), so that token is how we know whether more pages remain.
type searchResponse struct {
	Issues        []apiIssue `json:"issues"`
	NextPageToken string     `json:"nextPageToken"`
}

// apiErrorResponse is the body Jira returns on a failed request. The search
// endpoint reports an invalid JQL query here: the human-readable reasons arrive
// in errorMessages (e.g. "Error in the JQL Query: ..."), with per-field problems
// in errors and softer notes in warningMessages. We surface these so the user
// sees Jira's own explanation instead of a raw JSON blob.
type apiErrorResponse struct {
	ErrorMessages   []string          `json:"errorMessages"`
	WarningMessages []string          `json:"warningMessages"`
	Errors          map[string]string `json:"errors"`
}

// toDomain maps a Jira API issue onto the clean domain entity. A missing status
// or project becomes an empty string, and a missing or unreadable creation date
// the zero time: a ticket's display must not fail the whole run. fields are the
// configured Jira fields already read off the issue, by alias.
func toDomain(raw apiIssue, fields map[string]string) issue.Issue {
	mapped := issue.Issue{Key: raw.Key, Title: raw.Fields.Summary, Fields: fields}

	if raw.Fields.Status != nil {
		mapped.Status = raw.Fields.Status.Name
	}

	if raw.Fields.Project != nil {
		mapped.Project = raw.Fields.Project.Key
		mapped.ProjectName = raw.Fields.Project.Name
	}

	if created, err := time.Parse(createdLayout, raw.Fields.Created); err == nil {
		mapped.Created = created
	}

	return mapped
}
