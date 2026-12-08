// Package jira fetches issue details from the Jira REST API. It is the adapter
// that implements the domain's issue.Provider port: it speaks Jira's wire format
// here and maps every response onto the clean issue.Issue entity, so nothing
// outside this package depends on Jira's JSON shape.
package jira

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
}

// apiProject is the project an issue belongs to.
type apiProject struct {
	Key  string `json:"key"`
	Name string `json:"name"`
}

// apiStatus is the workflow status of an issue (e.g. "Done").
type apiStatus struct {
	Name string `json:"name"`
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
