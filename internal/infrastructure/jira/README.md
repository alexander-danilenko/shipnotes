# `jira` — the Jira adapter

The Jira REST API client. It implements issue.Provider (load issues by key) and application.IssueSearcher (run the filter JQL), maps Jira's JSON onto the domain Issue, and turns network and API failures into messages with troubleshooting steps. It also loads the fields `jira.fields` configures: it resolves each one to a Jira field ID from Jira's field list, adds the IDs to its searches, turns each value into one readable string, and warns about every field it has to leave blank.

## File map

Files are named `<subject>.<role>.go` and grouped by role (see "File naming" in the root `CLAUDE.md`).

```text
Adapters
  client.adapter.go                  Client: LoadByKeys and SearchByJQL, batched and paged.
Mappers
  issue.mapper.go                    Jira API issue -> issue.Issue.
  field_value.mapper.go              One Jira field value -> one readable string.
DTOs
  api_error_response.dto.go          The body Jira returns on a failed request.
  api_field.dto.go                   One entry of Jira's field list: an ID and a name.
  api_fields.dto.go                  The issue fields the notes use, plus every field raw.
  api_issue.dto.go                   One issue as Jira's API returns it.
  api_project.dto.go                 The project an issue belongs to.
  api_status.dto.go                  An issue's workflow status.
  configured_field.dto.go            One jira.fields entry: alias, field and where it was set.
  search_response.dto.go             One page of a search response.
Errors
  api.errors.go                      APIError: Jira answered with an error status, with guidance.
  network.errors.go                  NetworkError: Jira could not be reached.
Helpers
  field_resolution.go                Client's unexported jira.fields work: alias checks, ID resolution, values, warnings.
Package doc
  doc.go                             Package documentation.
Tests
  client.adapter_test.go             Client against a fake Jira server.
  client_fields.adapter_test.go      jira.fields resolution and warnings against a fake Jira server.
  field_value.mapper_test.go         Every value shape and its readable string.
```
