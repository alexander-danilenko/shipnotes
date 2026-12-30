# `domain` — the core

The domain layer: the entities, the rules that group commits into release notes, and the ports (interfaces) the core needs from the outside world. It does no I/O and imports only the standard library and other domain packages; infrastructure implements its ports.

## File map

Files are named `<subject>.<role>.go` and grouped by role (see "File naming" in the root `CLAUDE.md`).

```text
Folders
  commit/   The Commit entity and the port that reads commits.
  issue/    The Issue entity and the port that loads issues.
  notes/    The release-notes model and the builder that assembles it.
  report/   The port for progress messages.
  routing/  The routing rules engine: conditions, rules, Classify.
```
