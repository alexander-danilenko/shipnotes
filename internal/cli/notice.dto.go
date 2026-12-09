package cli

// notice is one message the resolver wants shown to the user. The text holds
// no emoji: the printer adds the warning sign to warnings.
type notice struct {
	severity noticeSeverity
	text     string
}
