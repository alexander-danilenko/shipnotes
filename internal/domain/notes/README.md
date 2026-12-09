# `notes` — the release-notes model

The release-notes model and the builder that assembles it. The builder takes the range's commits, finds each commit's ticket keys, loads the tickets, runs the routing rules, orders groups, projects and tickets, and optionally rewrites pull-request, hash and ticket references into links. The model is index-rich: it is exactly what the JSON output and every Markdown template read.

## File map

Files are named `<subject>.<role>.go` and grouped by role (see "File naming" in the root `CLAUDE.md`).

```text
Services
  builder.service.go                    Builder: commits + tickets + routing rules -> ReleaseNotes.
Ports
  github_index.port.go                  Port: which pull requests and commits exist on GitHub.
  renderer.port.go                      Port: turn the model into its final text.
DTOs
  release_notes.dto.go                  ReleaseNotes: the whole model, the root of the JSON output.
  commit.dto.go                         One commit kept in the notes.
  coordinates.dto.go                    The repository and Jira base URLs links are built from.
  group.dto.go                          One group: its commits and its own tickets index.
  project.dto.go                        One Jira project with tickets in the notes.
  project_name.dto.go                   A configured Jira project title.
  pull_request.dto.go                   A pull request a commit refers to.
  settings.dto.go                       The configured rules the builder follows.
  ticket.dto.go                         One Jira ticket in the notes.
Helpers
  links.go                              Commit, pull-request and ticket URLs; link rewriting in commit text.
  ordering.go                           Ordering helpers: config order first, tickets by date then key.
  release_notes_assembly.go             Builder-only ReleaseNotes methods that add commits, projects and tickets.
  resolved_ticket.go                    Everything derived about one ticket key, worked out once.
Package doc
  doc.go                                Package documentation.
Tests
  builder.service_test.go               Grouping, ordering, filters and missing tickets.
  builder_github_links.service_test.go  GitHub link rewriting.
  builder_ticket_links.service_test.go  Jira ticket link rewriting.
```
