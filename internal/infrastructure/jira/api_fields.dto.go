package jira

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
