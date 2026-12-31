package notes

// Run records how the run chose its inputs, so the notes say what they were
// built from: a wrong range or shipped ref is visible in the output instead of
// looking the same as "nothing found".
type Run struct {
	RangeStart RangeStart `json:"range_start"`
	RangeEnd   RangeEnd   `json:"range_end"`
	ShippedRef ShippedRef `json:"shipped_ref"`
	// Remote is the configured git.remote, or "" when unset (the first remote
	// is then used to find the newest release tag).
	Remote string `json:"remote"`
	// JiraFilterJQL is the jira.filter.jql query the run used, or "" when Jira
	// is off or no query is set.
	JiraFilterJQL string `json:"jira_filter_jql"`
	// Workdirs are the folders whose commits the run selected, relative to the
	// repository directory, or absolute when a folder is not below it by name.
	// Empty means that the run selected every commit.
	Workdirs []string `json:"workdirs"`
	// CommitsInRange counts every commit in the range. It is the sum of the
	// next two numbers.
	CommitsInRange int `json:"commits_in_range"`
	// CommitsFilteredOut counts the commits that change no file in Workdirs.
	CommitsFilteredOut int `json:"commits_filtered_out"`
	// CommitsSelected counts the commits that the routing rules ran over: the
	// kept and the skipped ones.
	CommitsSelected int `json:"commits_selected"`
}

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

// RangeStartSource says where the range start came from. Its values are the
// JSON output's spelling.
type RangeStartSource string

const (
	// RangeStartFromArgument: the <ref> argument on the command line.
	RangeStartFromArgument RangeStartSource = "argument"
	// RangeStartFromLastRef: the git.last_ref config key.
	RangeStartFromLastRef RangeStartSource = "last_ref"
	// RangeStartFromNewestTag: the newest tag on the remote that HEAD contains.
	RangeStartFromNewestTag RangeStartSource = "newest_tag"
)

// RangeEnd is the last commit of the range: the current checkout.
type RangeEnd struct {
	Ref  string `json:"ref"`  // always "HEAD"
	Hash string `json:"hash"` // full hash of HEAD, or "" when it does not resolve
}

// ShippedRef is the branch or tag scanned for already-released work, and
// where that choice came from.
type ShippedRef struct {
	// Ref is the scanned branch or tag, or "" when already-shipped detection
	// by the shipped ref is off.
	Ref    string           `json:"ref"`
	Source ShippedRefSource `json:"source"`
}

// ShippedRefSource says where the shipped ref came from. Its values are the
// JSON output's spelling.
type ShippedRefSource string

const (
	// ShippedRefFromConfig: the git.shipped_ref config key.
	ShippedRefFromConfig ShippedRefSource = "config"
	// ShippedRefFromDefaultBranch: the repository's default branch, inferred
	// from the git remote.
	ShippedRefFromDefaultBranch ShippedRefSource = "default_branch"
	// ShippedRefNone: no shipped ref resolved, so the shipped-ref scan is off.
	ShippedRefNone ShippedRefSource = "none"
)
