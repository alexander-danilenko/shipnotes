package notes

// EvidenceLocation says where the commit a piece of shipped evidence names can
// be found. Its values are the JSON output's spelling.
type EvidenceLocation string

const (
	// InCommits: the commit is a key of ReleaseNotes.Commits.
	InCommits EvidenceLocation = "commits"
	// InSkippedCommits: the commit is a key of ReleaseNotes.SkippedCommits.
	InSkippedCommits EvidenceLocation = "skipped_commits"
	// OnShippedRef: the commit is outside the range, on the shipped ref.
	OnShippedRef EvidenceLocation = "shipped_ref"
)
