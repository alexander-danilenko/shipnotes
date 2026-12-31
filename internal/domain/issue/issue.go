// Package issue is the issue domain: the Issue entity and Provider, the port
// that loads issues by key. It is deliberately free of any Jira-API or JSON
// detail: the Jira adapter in the infrastructure layer maps the API response
// onto this clean entity, so the rest of the program never depends on Jira's
// wire format.
package issue

import (
	"context"
	"time"
)

// Issue is a single tracked issue, reduced to the fields the release notes use.
// A missing title or status is represented by an empty string; callers decide
// how to display that (the shipnotes builder shows "Unknown").
type Issue struct {
	// Key is the issue key, e.g. "PROJ-123".
	Key string
	// Title is the issue summary/title, or "" when it could not be loaded.
	Title string
	// Status is the workflow status name (e.g. "Done"), or "" when unknown.
	Status string
	// Project is the key of the issue's project, e.g. "PROJ", or "" when unknown.
	Project string
	// ProjectName is the project's display name, or "" when unknown.
	ProjectName string
	// Created is when the issue was created; the zero time when unknown. The
	// notes order tickets by it.
	Created time.Time
	// Fields are the configured Jira fields (jira.fields), keyed by alias, each
	// already turned into one readable string; "" when the field is empty or
	// could not be read.
	Fields map[string]string
}

// Provider is the port for loading issues by key. The domain defines it; the
// Jira adapter in the infrastructure layer implements it, and tests provide a
// fake. Depending on this small interface (rather than a concrete Jira client)
// keeps the shipnotes builder easy to test in isolation.
type Provider interface {
	LoadByKeys(ctx context.Context, keys []string) ([]Issue, error)
}
