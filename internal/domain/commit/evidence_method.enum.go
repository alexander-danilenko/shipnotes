package commit

// EvidenceMethod names how git showed that a commit's change already went out.
// Its values are the JSON output's spelling.
type EvidenceMethod string

const (
	// ShippedRefTrailer: a commit on the shipped ref carries a `cherry picked
	// from commit …` trailer naming this commit.
	ShippedRefTrailer EvidenceMethod = "shipped_ref_trailer"
	// XTrailer: another commit in the range is linked to this one by a
	// `cherry picked from commit …` trailer, in either direction.
	XTrailer EvidenceMethod = "x_trailer"
	// PatchID: another commit in the range carries the identical change (the
	// same `git patch-id`).
	PatchID EvidenceMethod = "patch_id"
)
