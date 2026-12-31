// Package jira is the client of the Jira REST API. It implements the domain's
// issue.Provider port (load issues by key) and the application's IssueSearcher
// port (run the filter JQL). It speaks Jira's wire format here and maps every
// response onto the clean issue.Issue entity, so nothing outside this package
// depends on Jira's JSON shape. Network and API failures become messages with
// troubleshooting steps.
//
// It also loads the fields that jira.fields configures: it resolves each one to
// a Jira field ID, turns each value into one readable string, and warns about
// every field it has to leave blank.
package jira
