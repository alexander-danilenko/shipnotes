package cli

import "github.com/alexander-danilenko/shipnotes/internal/domain/notes"

// repositoryContext is what the resolver settled on: the GitHub base URL used
// for links (empty when there is none), the ref that holds already-released
// work (empty when already-shipped detection is off), the commit the range
// starts after, the record of how each was chosen for the notes, and the
// notices to print, in order.
type repositoryContext struct {
	githubBaseURL string
	shippedRef    string
	rangeStart    string
	run           notes.Run
	notices       []notice
}

func (c *repositoryContext) warn(text string) {
	c.notices = append(c.notices, notice{severity: noticeWarning, text: text})
}

func (c *repositoryContext) note(text string) {
	c.notices = append(c.notices, notice{severity: noticeNote, text: text})
}
