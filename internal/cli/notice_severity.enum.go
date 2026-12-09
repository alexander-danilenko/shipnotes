package cli

// noticeSeverity says how a notice is printed: a note is dimmed, a warning is
// highlighted with a warning sign.
type noticeSeverity int

const (
	noticeNote noticeSeverity = iota
	noticeWarning
)
