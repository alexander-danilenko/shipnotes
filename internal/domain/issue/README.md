# `issue` — tracker issues

The Issue entity: one tracked issue (a Jira ticket), reduced to the fields the release notes use. Its port, Provider, is how the builder loads issues by key.

## File map

Files are named `<subject>.<role>.go` and grouped by role (see "File naming" in the root `CLAUDE.md`).

```text
Entities
  issue.entity.go   Issue: key, title, status, project and creation date.
Ports
  provider.port.go  Port: load issues by key.
```
