package notes

// ShippedRef is the branch or tag scanned for already-released work, and
// where that choice came from.
type ShippedRef struct {
	// Ref is the scanned branch or tag, or "" when already-shipped detection
	// by the shipped ref is off.
	Ref    string           `json:"ref"`
	Source ShippedRefSource `json:"source"`
}
