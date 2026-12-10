package notes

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
