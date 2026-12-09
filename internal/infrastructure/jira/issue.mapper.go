package jira

import (
	"time"

	"github.com/alexander-danilenko/shipnotes/internal/domain/issue"
)

// toDomain maps a Jira API issue onto the clean domain entity. A missing status
// or project becomes an empty string, and a missing or unreadable creation date
// the zero time: a ticket's display must not fail the whole run.
func toDomain(raw apiIssue) issue.Issue {
	mapped := issue.Issue{Key: raw.Key, Title: raw.Fields.Summary}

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
