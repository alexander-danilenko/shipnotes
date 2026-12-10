package notes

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
