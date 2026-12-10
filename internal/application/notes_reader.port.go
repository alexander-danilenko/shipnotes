package application

import "github.com/alexander-danilenko/shipnotes/internal/domain/notes"

// NotesReader reads back a document that --format=json wrote, so `shipnotes
// render` can render it again without git or Jira. The jsonoutput adapter
// reads a file, or standard input when the path is "-". It is an application
// port because reading a saved document is orchestration plumbing, like Writer.
type NotesReader interface {
	Read(path string) (notes.ReleaseNotes, error)
}
