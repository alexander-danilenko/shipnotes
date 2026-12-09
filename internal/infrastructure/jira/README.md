# `jira` — the Jira adapter

The Jira REST API client. It implements issue.Provider (load issues by key) and application.IssueSearcher (run the filter JQL), maps Jira's JSON onto the domain Issue, and turns network and API failures into messages with troubleshooting steps.

## File map

Files are named `<subject>.<role>.go` and grouped by role (see "File naming" in the root `CLAUDE.md`).

```text
Adapters
  client.adapter.go          Client: LoadByKeys and SearchByJQL, batched and paged.
Mappers
  issue.mapper.go            Jira API issue -> issue.Issue.
DTOs
  api_error_response.dto.go  The body Jira returns on a failed request.
  api_fields.dto.go          The issue fields the notes use.
  api_issue.dto.go           One issue as Jira's API returns it.
  api_project.dto.go         The project an issue belongs to.
  api_status.dto.go          An issue's workflow status.
  search_response.dto.go     One page of a search response.
Errors
  api.errors.go              APIError: Jira answered with an error status, with guidance.
  network.errors.go          NetworkError: Jira could not be reached.
Package doc
  doc.go                     Package documentation.
Tests
  client.adapter_test.go     Client against a fake Jira server.
```
