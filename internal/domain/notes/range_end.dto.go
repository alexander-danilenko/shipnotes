package notes

// RangeEnd is the last commit of the range: the current checkout.
type RangeEnd struct {
	Ref  string `json:"ref"`  // always "HEAD"
	Hash string `json:"hash"` // full hash of HEAD, or "" when it does not resolve
}
