// Package commit is the commit domain: the Commit entity and the rules that
// interpret a commit's message (which commits it says it was cherry-picked
// from or reverts). It is pure domain logic — it knows nothing about git, the
// command line, or how commits are read from disk; the infrastructure layer
// produces Commit values and the rest of the program reasons about them here.
package commit

import "regexp"

// Commit is one git commit, reduced to the pieces the release notes need.
// Which tickets it carries and which groups it joins are not decided here: the
// notes builder reads them from the message with the configured patterns and
// routing rules.
type Commit struct {
	// CanonicalHash is the full 40-character commit hash.
	CanonicalHash string
	// Hash is the short 7-character hash shown in tables.
	Hash string
	// Authors are the unique author names (primary plus any co-authors),
	// kept in the order they were first seen.
	Authors []string
	// Topic is the first line of the commit message (the subject).
	Topic string
	// Message is the full commit message body.
	Message string
	// ShippedEvidence lists why this commit's change has already gone out, on
	// either of two kinds of evidence: the release branch says it
	// cherry-picked this commit, or another commit in the same range carries the
	// very same change (linked by a `cherry-pick -x` trailer, or simply
	// identical in content) and so lands it twice. Empty when there is none.
	//
	// It cannot be decided from the message alone — both questions look outside
	// the single commit — so the adapter fills it after reading the log, using
	// ExtractCherryPickSources to find the explicit links.
	ShippedEvidence []ShippedEvidence
}

// IsAlreadyShipped reports whether any evidence says this commit's change has
// already gone out. It is derived from ShippedEvidence, so the two always agree.
func (c Commit) IsAlreadyShipped() bool {
	return len(c.ShippedEvidence) > 0
}

// cherryPickSourcePattern matches the trailer `git cherry-pick -x` appends to a
// message: `(cherry picked from commit <hash>)`.
//
// The hash capture is deliberately strict — 7 to 40 lowercase hex characters,
// exactly the shape git itself writes. The value comes from commit-message
// text, which anyone who can land a commit controls, and it is later handed to
// the git command line; refusing to recognise anything else keeps a malformed
// or hostile "hash" from ever reaching that boundary.
var cherryPickSourcePattern = regexp.MustCompile(`\(cherry picked from commit ([0-9a-f]{7,40})\)`)

// ExtractCherryPickSources returns the commits a message says it was
// cherry-picked from, de-duplicated in first-seen order. Only git's own `-x`
// trailer is recognised, so a message written without `-x` yields nothing. It
// always returns a non-nil slice so callers can range over it freely.
//
// A message can carry more than one trailer: cherry-picking an already
// cherry-picked commit appends a second line, one per hop.
func ExtractCherryPickSources(message string) []string {
	return extractHashes(cherryPickSourcePattern, message)
}

// revertedCommitPattern matches the line `git revert` writes into a message:
// `This reverts commit <hash>.` The hash capture is as strict as the cherry-pick
// one, for the same reason.
var revertedCommitPattern = regexp.MustCompile(`This reverts commit ([0-9a-f]{7,40})\b`)

// ExtractRevertedCommits returns the commits a message says it reverts,
// de-duplicated in first-seen order. Only git's own generated line is
// recognised. It always returns a non-nil slice.
func ExtractRevertedCommits(message string) []string {
	return extractHashes(revertedCommitPattern, message)
}

// extractHashes returns the hashes pattern's first group captures in message,
// de-duplicated in first-seen order and never nil.
func extractHashes(pattern *regexp.Regexp, message string) []string {
	hashes := []string{}
	seen := map[string]bool{}

	for _, match := range pattern.FindAllStringSubmatch(message, -1) {
		hash := match[1]
		if !seen[hash] {
			seen[hash] = true
			hashes = append(hashes, hash)
		}
	}

	return hashes
}
