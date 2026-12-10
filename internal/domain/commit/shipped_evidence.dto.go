package commit

// ShippedEvidence is one piece of evidence that a commit's change already went
// out: the method that found it and the other commit it points at.
type ShippedEvidence struct {
	// Method is how the evidence was found.
	Method EvidenceMethod
	// Hash is the full hash of the other commit: the copy on the shipped ref
	// for ShippedRefTrailer, the paired commit in the range otherwise.
	Hash string
	// ShortHash is the first 7 characters of Hash.
	ShortHash string
	// Ref is the shipped ref the copy sits on, for ShippedRefTrailer only; ""
	// for the other methods.
	Ref string
}
