package application

// Result reports what happened, so the caller can print a friendly summary.
type Result struct {
	CommitCount int
	OutputPath  string
}
