// Package notes is the shipnotes domain: the data model that describes a set of
// release notes and the Builder that assembles it from commits, tickets and the
// routing rules' decisions. It depends on the commit, issue and routing domains
// and on the report and renderer ports, never on git, Jira, the filesystem, or
// the terminal.
//
// The Builder finds each commit's ticket keys, loads the tickets, runs the
// routing rules, orders groups, projects and tickets, and optionally rewrites
// pull-request, hash and ticket references into links. It also records how the
// run chose its range, what each rule matched, the commits a rule skipped, why
// a commit counts as already shipped, and the gate failures that block the
// release.
//
// Everything it needs from Jira is one optional value, Settings.Jira. Nil means
// Jira is off: no commit has a ticket, and Jira is never asked for anything.
//
// ReleaseNotes is the root of the model. It is exactly what the JSON output and
// every Markdown template read.
package notes
