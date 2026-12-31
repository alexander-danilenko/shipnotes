package application

import (
	"context"

	"github.com/alexander-danilenko/shipnotes/internal/domain/notes"
)

// IssueSearcher resolves a JQL query into the keys of the issues it matches,
// used only when the config sets jira.filter.jql. The Jira client implements it. Keeping
// it behind a port lets the use case turn the query into the release issue list
// without the application layer depending on the Jira adapter.
type IssueSearcher interface {
	SearchByJQL(ctx context.Context, jql string) ([]string, error)
}

// NotesReader reads back a document that --format=json wrote, so `shipnotes
// render` can render it again without git or Jira. The jsonoutput adapter
// reads a file, or standard input when the path is "-". It is an application
// port because reading a saved document is orchestration plumbing, like Writer.
type NotesReader interface {
	Read(path string) (notes.ReleaseNotes, error)
}

// Writer persists the rendered notes and reports where they went. The fileoutput
// adapter writes a file and reports its path; the stdoutput adapter writes to
// standard output and reports "stdout". It is an application port because
// writing the document is orchestration plumbing, not domain logic.
type Writer interface {
	Write(content, path string) (string, error)
}
