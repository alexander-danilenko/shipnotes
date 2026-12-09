# `conditions` — leaf routing conditions

Every leaf condition a routing rule can use, one file each, listed in the Registry. To add a condition, add one `<key>.condition.go` with its Definition and one line to `registry.go`: the config's rule walk reads the key, value kind and Jira need from there.

## File map

Files are named `<subject>.<role>.go` and grouped by role (see "File naming" in the root `CLAUDE.md`).

```text
Conditions
  already_shipped.condition.go      already_shipped: the commit's already-shipped flag.
  body.condition.go                 body: matches the whole commit message.
  subject.condition.go              subject: matches the first line of the commit message.
  ticket_filter_match.condition.go  ticket_filter_match: whether jira.filter.jql returned the commit's tickets.
  ticket_project_code.condition.go  ticket_project_code: matches a ticket's project key.
  ticket_project_name.condition.go  ticket_project_name: matches a ticket's project name.
  ticket_status_label.condition.go  ticket_status_label: matches a ticket's status.
  ticket_title.condition.go         ticket_title: matches a ticket's title.
DTOs
  definition.dto.go                 Definition: a condition's key, value kind, Jira need and constructor.
Enums
  value_kind.enum.go                Regex or Bool: the value a condition takes.
Helpers
  holds.go                          Helpers that turn a function into a condition, and match any ticket.
  registry.go                       Registry: every condition, in docs order; Lookup by key.
Tests
  conditions.condition_test.go      Each condition against sample commits.
  registry_test.go                  Registry entries are complete and unique.
```
