// Package notes is the shipnotes domain: the data model that describes a set
// of release notes and the builder that assembles it from commits, tickets and
// the routing rules' decisions. It depends on the commit, issue and routing
// domains and on the report and renderer ports — never on git, Jira, the
// filesystem, or the terminal.
package notes
