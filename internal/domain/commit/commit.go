// Package commit is the commit domain: the Commit entity and the rules that
// interpret a commit's message (which commits it says it was cherry-picked from
// or reverts). It is pure domain logic: it knows nothing about git, the command
// line, or how commits are read from disk. An adapter behind the Repository
// port produces Commit values and the rest of the program reasons about them
// here.
package commit

import (
	"context"
	"regexp"
)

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
	// FilteredOut is set when the run selects commits by folder and this commit
	// changes no file in a selected one. The commit is still returned, because
	// it can be the evidence that a selected commit already shipped.
	FilteredOut bool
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

// Repository is the port for reading commits from a version-control system. The
// domain defines what it needs; an adapter in the infrastructure layer (the git
// adapter) implements it. Tests can supply a fake.
type Repository interface {
	// Log returns the commits from ref (exclusive) up to HEAD, oldest first.
	// ref is a commit hash or a branch or tag name. When it is malformed or does
	// not name a commit, the error says so in words for the user.
	Log(ctx context.Context, ref string) ([]Commit, error)
}
