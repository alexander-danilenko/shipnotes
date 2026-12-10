package notes

// RangeStart is the commit the range starts after, and where that choice came from.
type RangeStart struct {
	// Ref is the range start as given: the argument, git.last_ref, or the
	// newest release tag's name.
	Ref string `json:"ref"`
	// Hash is the full hash of the commit Ref points at, or "" when it does
	// not resolve.
	Hash   string           `json:"hash"`
	Source RangeStartSource `json:"source"`
}
