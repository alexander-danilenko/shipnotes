// Package jira fetches issue details from the Jira REST API. It is the adapter
// that implements the domain's issue.Provider port: it speaks Jira's wire format
// here and maps every response onto the clean issue.Issue entity, so nothing
// outside this package depends on Jira's JSON shape.
package jira
