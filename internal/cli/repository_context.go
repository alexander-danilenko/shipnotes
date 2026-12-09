package cli

// repositoryContext is what the resolver settled on: the GitHub base URL used
// for links (empty when there is none), the ref that holds already-released
// work (empty when already-shipped detection is off), the commit the range
// starts after, and the notices to print, in order.
type repositoryContext struct {
	githubBaseURL string
	shippedRef    string
	rangeStart    string
	notices       []notice
}

func (c *repositoryContext) warn(text string) {
	c.notices = append(c.notices, notice{severity: noticeWarning, text: text})
}

func (c *repositoryContext) note(text string) {
	c.notices = append(c.notices, notice{severity: noticeNote, text: text})
}
