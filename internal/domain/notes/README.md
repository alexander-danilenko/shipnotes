# `notes` — the release-notes model

The release-notes model and the builder that assembles it. The builder takes the range's commits, finds each commit's ticket keys, loads the tickets, runs the routing rules, orders groups, projects and tickets, and optionally rewrites pull-request, hash and ticket references into links. It also records how the run chose its range, what each routing rule matched, the commits a rule skipped, why a commit counts as already shipped, and the gate failures that block the release. The model is index-rich: it is exactly what the JSON output and every Markdown template read.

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
  gate_failure.dto.go                   One reason the release gate failed.
  group.dto.go                          One group: its commits and its own tickets index.
  project.dto.go                        One Jira project with tickets in the notes.
  project_name.dto.go                   A configured Jira project title.
  pull_request.dto.go                   A pull request a commit refers to.
  range_end.dto.go                      The range's last commit: HEAD and its hash.
  range_start.dto.go                    The commit the range starts after, and where it came from.
  routing_step.dto.go                   What one matching routing rule did to a commit.
  rule.dto.go                           One routing rule, its actions, and the commits it matched.
  rule_action.dto.go                    One action of a routing rule.
  run.dto.go                            How the run chose its range, shipped ref and Jira filter.
  settings.dto.go                       The configured rules the builder follows.
  shipped_evidence.dto.go               One reason a commit counts as already shipped.
  shipped_ref.dto.go                    The ref scanned for released work, and where it came from.
  skipped_commit.dto.go                 One commit a routing rule's skip dropped.
  ticket.dto.go                         One Jira ticket in the notes.
Enums
  evidence_location.enum.go             Where the commit a piece of evidence names is: commits, skipped commits or shipped ref.
  gate_check.enum.go                    What found a gate failure: rule, missing_tickets or ungrouped.
  range_start_source.enum.go            Where the range start came from: argument, last_ref or newest tag.
  shipped_ref_source.enum.go            Where the shipped ref came from: config, default branch or none.
Helpers
  links.go                              Commit, pull-request and ticket URLs; link rewriting in commit text.
  ordering.go                           Ordering helpers: config order first, tickets by date then key.
  release_notes_assembly.go             Builder-only ReleaseNotes methods that add commits, skipped commits, rules, projects, tickets and gate failures.
  resolved_ticket.go                    Everything derived about one ticket key, worked out once.
Package doc
  doc.go                                Package documentation.
Tests
  builder.service_test.go               Grouping, ordering, filters, missing tickets, the routing record, shipped evidence and gate failures.
  builder_github_links.service_test.go  GitHub link rewriting.
  builder_ticket_links.service_test.go  Jira ticket link rewriting.
```
