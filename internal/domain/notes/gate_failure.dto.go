package notes

// GateFailure is one reason the release gate failed. A run with any gate
// failure still writes its notes, then exits with code 2.
type GateFailure struct {
	// Check is what found the failure.
	Check GateCheck `json:"check"`
	// Reason says why, in words: a fail action's own text, or a fixed sentence
	// for a fail_on check.
	Reason string `json:"reason"`
	// Commit is the failing commit's key in ReleaseNotes.Commits; "" for a
	// missing ticket.
	Commit string `json:"commit"`
	// Ticket is the missing ticket's key in ReleaseNotes.Tickets; "" for a
	// commit's failure.
	Ticket string `json:"ticket"`
}
