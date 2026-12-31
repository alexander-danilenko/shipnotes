// Package git runs the git command. Repository implements the commit.Repository
// port: it validates the range start, reads and parses the log, and records the
// evidence of already-shipped work from cherry-pick trailers and patch ids.
// GithubIndex implements the notes.GithubIndex port: it tells which pull
// requests and commits exist on GitHub.
//
// The functions in remote.go infer the GitHub base URL, the default branch and
// the newest reachable tag, and resolve a ref to its commit.
package git

import (
	"context"
	"fmt"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/alexander-danilenko/shipnotes/internal/domain/commit"
	"github.com/alexander-danilenko/shipnotes/internal/domain/report"
)

// validHashFormat accepts the references the tool understands: HEAD, HEAD~N, a
// 7-40 character hex hash, or a hex hash with a ~N suffix. Validating the format
// before passing it to git prevents command injection.
var validHashFormat = regexp.MustCompile(`^(HEAD|HEAD~\d+|[a-fA-F0-9]{7,40}(?:~\d+)?)$`)

// validRefName accepts the shapes a branch or tag name can take — "master",
// "origin/main", "release/2.1", "v1.0.0". It must begin with an alphanumeric so
// the value can never be read by git as an option rather than a ref.
var validRefName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/-]*$`)

// IsValidRefName reports whether ref is safe to pass to git as a branch or tag
// name. The cli uses it to reject an explicit --shipped-ref typo up front.
//
// Beyond the allowed characters, it applies the `git check-ref-format` rules
// those characters can still break, so a bad name fails here with shipnotes'
// own message instead of later with git's: no "..", no "//", no path component
// starting with "." or ending with ".lock", and no trailing "/" or ".".
func IsValidRefName(ref string) bool {
	if !validRefName.MatchString(ref) {
		return false
	}

	if strings.Contains(ref, "..") || strings.HasSuffix(ref, ".") {
		return false
	}

	// An empty component is a "//" or a trailing "/".
	for component := range strings.SplitSeq(ref, "/") {
		if component == "" || strings.HasPrefix(component, ".") || strings.HasSuffix(component, ".lock") {
			return false
		}
	}

	return true
}

// Repository runs git commands inside a specific repository directory. It
// implements commit.Repository.
type Repository struct {
	workingDir string
	reporter   report.Reporter
	// shippedRef names the branch or tag that holds already-released work, e.g.
	// "origin/main". Commits it says it cherry-picked are marked as already
	// shipped. Empty turns that detection off.
	shippedRef string
}

// New returns a Repository bound to the given repository directory. shippedRef
// is the already-released branch or tag (see the field); pass "" to disable
// already-shipped detection.
func New(workingDir string, reporter report.Reporter, shippedRef string) *Repository {
	return &Repository{workingDir: workingDir, reporter: reporter, shippedRef: shippedRef}
}

// isValidHashFormat reports whether ref has an acceptable shape. It does not
// check whether the commit actually exists — Validate does that.
func isValidHashFormat(ref string) bool {
	return validHashFormat.MatchString(ref)
}

// isValidRangeStart reports whether ref can start the reported range: a commit
// hash shape, or a branch or tag name such as "v1.1.0". Either way the value is
// safe to hand to git, because neither shape can begin with "-".
func isValidRangeStart(ref string) bool {
	return isValidHashFormat(ref) || IsValidRefName(ref)
}

// invalidRangeStartError is the usage error for a range start of the wrong shape.
func invalidRangeStartError(ref string) error {
	return fmt.Errorf(
		"invalid range start: %s. Must be HEAD, HEAD~N, 7-40 hex characters, or a branch or tag name", ref,
	)
}

// Validate checks that ref exists in the repository.
//
// It returns an error only when the format is invalid (a programming/usage
// mistake). When the format is fine but the commit is simply not found, it
// returns (false, nil) so the caller can show a friendly message.
func (r *Repository) Validate(ctx context.Context, ref string) (bool, error) {
	if !isValidRangeStart(ref) {
		return false, invalidRangeStartError(ref)
	}

	r.reporter.Status("Validating commit...")

	_, err := r.run(ctx, "rev-parse", "--verify", "--quiet", ref)
	if err != nil {
		r.reporter.Failure("✗ Invalid commit")

		if isNotARepoError(err) {
			r.reporter.Warn(fmt.Sprintf(
				"⚠️  Make sure you're running this command from a git repository (current dir: %s)",
				r.workingDir,
			))
		}

		return false, nil
	}

	r.reporter.Success("✓ Valid commit")

	return true, nil
}

// Log returns the commits from ref (exclusive) up to HEAD, oldest first. ref is
// a commit hash or a branch or tag name. It runs git in a stable, easy-to-parse
// format and turns that output into domain commits.
func (r *Repository) Log(ctx context.Context, ref string) ([]commit.Commit, error) {
	if !isValidRangeStart(strings.TrimSpace(ref)) {
		return nil, invalidRangeStartError(ref)
	}

	r.reporter.Status("Fetching commits...")

	rangeStart := strings.TrimSpace(ref)

	// Three independent reads of the same repository: the range itself, what the
	// release branch says it cherry-picked, and the patch ids of the range. None
	// needs another's answer, and the last two walk history that can be long, so
	// they run together and the slowest one sets the wait.
	//
	// Nothing here touches the reporter — progress stays on this goroutine, so
	// the console is never written to from two places at once.
	var (
		wait        sync.WaitGroup
		output      string
		err         error
		released    map[string][]string
		patchGroups map[string][]string
	)

	wait.Go(func() {
		output, err = r.run(ctx,
			"-c", "color.ui=false",
			"--no-pager",
			"log",
			"--reverse",
			rangeStart+"..HEAD",
			"--pretty=format:commit %H%nAuthor: %an <%ae>%nDate: %ai%n%n%B%n---%n",
			"--date=iso",
		)
	})

	wait.Go(func() {
		released = r.releasedSources(ctx)
	})

	wait.Go(func() {
		patchGroups = r.patchIDs(ctx, rangeStart)
	})

	wait.Wait()

	if err != nil {
		r.reporter.Failure("✗ Failed to fetch commits")

		return nil, err
	}

	r.reporter.Success("✓ Commits fetched")

	commits := parse(output)
	markAlreadyShipped(commits, released, r.shippedRef)
	r.markDuplicates(ctx, commits, patchGroups)

	return commits, nil
}

// newEvidence returns one piece of shipped evidence pointing at hash, a full
// 40-character commit hash as git prints it.
func newEvidence(method commit.EvidenceMethod, hash, ref string) commit.ShippedEvidence {
	return commit.ShippedEvidence{Method: method, Hash: hash, ShortHash: hash[:7], Ref: ref}
}

// fullHashes returns hashes with each short one replaced by the full hash of the
// commit it names, de-duplicated in first-seen order. A short hash that is
// unknown or ambiguous is kept as it is, so it matches no commit.
//
// Git resolves it, because a prefix comparison with the range cannot see a
// commit outside the range that shares the prefix. That costs one git process
// per short hash, which stays rare: `git cherry-pick -x` writes full ones.
func (r *Repository) fullHashes(ctx context.Context, hashes []string) []string {
	const fullLength = 40

	resolved := make([]string, 0, len(hashes))

	for _, hash := range hashes {
		if len(hash) < fullLength {
			output, err := r.run(ctx, "rev-parse", "--verify", "--quiet", hash+"^{commit}")
			// A branch or tag named like the hash wins in git; the prefix rejects it.
			if full := strings.TrimSpace(output); err == nil && strings.HasPrefix(full, hash) {
				hash = full
			}
		}

		if !slices.Contains(resolved, hash) {
			resolved = append(resolved, hash)
		}
	}

	return resolved
}

// markAlreadyShipped records evidence on the commits in the range whose change
// has already been released: one entry per copy on shippedRef that names the
// commit.
//
// The evidence is on the release branch, not in the range. When a fix is
// cherry-picked out to a release branch, git writes the `cherry picked from
// commit …` trailer on the *copy*, naming the original — so the commit that
// later arrives in this range is the original and carries no trailer at all.
// Reading the range alone can never recognise it; the only record of the
// release lives in what the release branch says it took.
//
// So the lookup runs the other way: releasedSources collects every commit the
// release ref claims to have copied, and anything in the range named there has
// already shipped.
func markAlreadyShipped(commits []commit.Commit, released map[string][]string, shippedRef string) {
	for i := range commits {
		for _, copyHash := range released[commits[i].CanonicalHash] {
			commits[i].ShippedEvidence = append(commits[i].ShippedEvidence,
				newEvidence(commit.ShippedRefTrailer, copyHash, shippedRef))
		}
	}
}

// releasedSources returns the commits the release ref says it already carries a
// copy of, read from the cherry-pick trailers in its history, each mapped to the
// hashes of its copies on that ref.
//
// The ref is format-checked here, where it reaches the git command line, so the
// adapter never passes git an argument it has not validated itself.
//
// No ref, an unreadable ref, or a history with no trailers all yield nothing,
// and the notes then keep every commit: absent evidence is not evidence of a
// release. Scanning the whole ref rather than a bounded slice of it is
// deliberate — a copy can be older than the range it was taken from, so any
// cutoff risks missing one.
func (r *Repository) releasedSources(ctx context.Context) map[string][]string {
	if !IsValidRefName(r.shippedRef) {
		return nil
	}

	// Each commit starts with a NUL byte, then its hash on the first line and
	// its message below, so a copy's hash stays paired with its own trailers.
	output, err := r.run(ctx,
		"-c", "color.ui=false",
		"--no-pager",
		"log",
		"--grep=cherry picked from commit",
		"--format=%x00%H%n%B",
		r.shippedRef,
	)
	if err != nil {
		return nil
	}

	sources := map[string][]string{}

	for block := range strings.SplitSeq(output, "\x00") {
		copyHash, message, ok := strings.Cut(block, "\n")
		if !ok {
			continue
		}

		for _, source := range r.fullHashes(ctx, commit.ExtractCherryPickSources(message)) {
			if !slices.Contains(sources[source], copyHash) {
				sources[source] = append(sources[source], copyHash)
			}
		}
	}

	return sources
}

// markDuplicates flags the commits that land the *same* change twice inside the
// reported range.
//
// This is the other half of the workflow markAlreadyShipped serves. When a fix
// is applied to the release branch directly and the development branch is later
// merged in, both copies end up inside one range: the original that came over
// with the merge, and the copy that shipped ahead of it. The release-ref scan
// alone flags only the original — nothing names the copy.
//
// Two kinds of evidence pair them up, and they catch different cases. A
// `cherry-pick -x` trailer naming another commit *in this range* is an explicit
// link that survives a pick which had to be adapted around a conflict. An
// identical patch id is content equality, which is the only thing left when the
// pick was made without `-x` (through a web UI, say).
//
// Matching is per commit: every member of a matched pair gets evidence naming
// the other, because each copy on its own is a change that already went out.
// A patch id group of several copies gives each member one entry per other
// member, listed in range order.
//
// One case shares a patch id without being a copy: a change that was reverted
// and then reapplied. The reapply carries the original's exact diff, so a patch
// id group whose member is named by an in-range `This reverts commit …` line is
// a revert history, not a duplicate, and is left alone.
func (r *Repository) markDuplicates(ctx context.Context, commits []commit.Commit, patchGroups map[string][]string) {
	inRange := make(map[string]int, len(commits))
	for i := range commits {
		inRange[commits[i].CanonicalHash] = i
	}

	// The explicit link: a commit here says it is a copy of a commit also here.
	for i := range commits {
		for _, source := range r.fullHashes(ctx, commit.ExtractCherryPickSources(commits[i].Message)) {
			if j, ok := inRange[source]; ok {
				commits[i].ShippedEvidence = append(commits[i].ShippedEvidence,
					newEvidence(commit.XTrailer, commits[j].CanonicalHash, ""))
				commits[j].ShippedEvidence = append(commits[j].ShippedEvidence,
					newEvidence(commit.XTrailer, commits[i].CanonicalHash, ""))
			}
		}
	}

	reverted := map[string]bool{}

	for i := range commits {
		for _, hash := range r.fullHashes(ctx, commit.ExtractRevertedCommits(commits[i].Message)) {
			reverted[hash] = true
		}
	}

	// Content equality: same patch, different hash.
	for _, hashes := range patchGroups {
		// A patch carried by a single commit is not a copy of anything, and a
		// patch that was reverted in between was reapplied, not shipped twice.
		if len(hashes) == 1 || slices.ContainsFunc(hashes, func(hash string) bool { return reverted[hash] }) {
			continue
		}

		// The group's members, sorted into range order so the evidence order is stable.
		var members []int

		for _, hash := range hashes {
			if i, ok := inRange[hash]; ok {
				members = append(members, i)
			}
		}

		slices.Sort(members)

		for _, i := range members {
			for _, j := range members {
				if i != j {
					commits[i].ShippedEvidence = append(commits[i].ShippedEvidence,
						newEvidence(commit.PatchID, commits[j].CanonicalHash, ""))
				}
			}
		}
	}
}

// patchIDs groups the commits in the range by the identity of the change they
// carry, as computed by `git patch-id`. The returned map is keyed by patch id;
// any entry holding more than one hash is the same change applied twice.
//
// Commits with no diff of their own — merges, empty commits — produce no patch
// id at all, so they can never be paired with anything.
//
// Like releasedSources, this fails open: any error yields nothing and the notes
// then keep every commit, because absent evidence is not evidence of a
// duplicate.
func (r *Repository) patchIDs(ctx context.Context, ref string) map[string][]string {
	output, err := r.runPiped(ctx,
		[]string{
			"-c", "color.ui=false",
			"--no-pager",
			"log",
			"--patch",
			"--format=commit %H",
			ref + "..HEAD",
		},
		[]string{"patch-id", "--stable"},
	)
	if err != nil {
		return nil
	}

	// Each line is "<patch id> <commit hash>".
	groups := map[string][]string{}

	for line := range strings.SplitSeq(output, "\n") {
		patchID, hash, ok := strings.Cut(strings.TrimSpace(line), " ")
		if !ok {
			continue
		}

		groups[patchID] = append(groups[patchID], hash)
	}

	return groups
}

// run executes `git <args...>` in the working directory and returns stdout.
// On failure the error carries git's stderr; see gitWithEnv.
func (r *Repository) run(ctx context.Context, args ...string) (string, error) {
	return gitIn(ctx, r.workingDir, args...)
}

// runPiped executes `git <first...> | git <second...>` in the working directory
// and returns the second command's stdout.
//
// The output of the first command is streamed into the second rather than held
// in memory: the one caller pipes a full release diff, which can be large.
func (r *Repository) runPiped(ctx context.Context, first, second []string) (string, error) {
	//nolint:gosec // G204: the program is always "git"; the ref argument is format-validated before reaching here.
	producer := exec.CommandContext(ctx, "git", first...)
	producer.Dir = r.workingDir

	//nolint:gosec // G204: the program is always "git"; these arguments are literals.
	consumer := exec.CommandContext(ctx, "git", second...)
	consumer.Dir = r.workingDir

	pipe, err := producer.StdoutPipe()
	if err != nil {
		return "", err
	}

	consumer.Stdin = pipe

	var stdout, producerErr, consumerErr strings.Builder

	consumer.Stdout = &stdout
	producer.Stderr = &producerErr
	consumer.Stderr = &consumerErr

	if err := producer.Start(); err != nil {
		return "", err
	}

	if err := consumer.Run(); err != nil {
		// The producer still holds the pipe; releasing it keeps the process from
		// lingering when the consumer died early.
		_ = producer.Wait()

		return "", fmt.Errorf("%w: %s", err, strings.TrimSpace(consumerErr.String()))
	}

	if err := producer.Wait(); err != nil {
		return "", fmt.Errorf("%w: %s", err, strings.TrimSpace(producerErr.String()))
	}

	return stdout.String(), nil
}

// isNotARepoError detects the "not a git repository" family of errors so we can
// offer a more helpful hint.
func isNotARepoError(err error) bool {
	if err == nil {
		return false
	}

	message := strings.ToLower(err.Error())

	return strings.Contains(message, "not a git repository") || strings.Contains(message, "not found")
}
