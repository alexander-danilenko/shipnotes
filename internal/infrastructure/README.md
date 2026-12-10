# `infrastructure` — the adapters

The infrastructure layer: the adapters that implement the domain's and the application's ports with real tools (git, the Jira REST API, the filesystem, the terminal, `text/template`, `encoding/json`), plus the config loader. Each package depends on the domain; none depends on another layer.

## File map

Files are named `<subject>.<role>.go` and grouped by role (see "File naming" in the root `CLAUDE.md`).

```text
Folders
  config/      Loads, merges, overrides and validates .shipnotes.yml.
  fileoutput/  Writes the output file (application.Writer).
  git/         Runs git: commits, remotes, the GitHub index.
  jira/        Jira REST API client (issue.Provider, IssueSearcher).
  jsonoutput/  Renders the model as JSON (notes.Renderer).
  markdown/    Renders Markdown with a template over the JSON (notes.Renderer).
  stdoutput/   Writes the notes to standard output for -o - (application.Writer).
  terminal/    Colored console output (report.Reporter).
```
