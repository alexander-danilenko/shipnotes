package notes

import "github.com/alexander-danilenko/shipnotes/internal/domain/commit"

// ShippedEvidence is one reason a commit counts as already shipped. It is
// self-contained because the commit it names may sit on the shipped ref,
// outside every map in the notes.
type ShippedEvidence struct {
	Method commit.EvidenceMethod `json:"method"`
	// Hash is the full hash of the other commit: the copy on the shipped ref,
	// or the paired commit in the range.
	Hash      string `json:"hash"`
	ShortHash string `json:"short_hash"`
	// URL is that commit's page on GitHub, or "" when the repository is unknown.
	URL      string           `json:"url"`
	Location EvidenceLocation `json:"location"`
	// Ref is the shipped ref for a shipped_ref_trailer entry; "" otherwise.
	Ref string `json:"ref"`
}
