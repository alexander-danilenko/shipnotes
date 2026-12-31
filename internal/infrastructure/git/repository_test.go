package git

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/alexander-danilenko/shipnotes/internal/domain/commit"
	"github.com/alexander-danilenko/shipnotes/internal/infrastructure/terminal"
)

func TestIsValidHashFormat(t *testing.T) {
	valid := []string{"HEAD", "HEAD~1", "HEAD~25", "abc1234", "ABCDEF0", "0123456789abcdef0123456789abcdef01234567", "abc1234~3"}
	invalid := []string{"", "   ", "HEAD~", "HEAD ", "abc12", "xyz1234", "abc1234;rm -rf", "0123456789abcdef0123456789abcdef012345678"}

	for _, ref := range valid {
		if !isValidHashFormat(ref) {
			t.Errorf("expected %q to be valid", ref)
		}
	}

	for _, ref := range invalid {
		if isValidHashFormat(ref) {
			t.Errorf("expected %q to be invalid", ref)
		}
	}
}

func TestIsNotARepoError(t *testing.T) {
	if !isNotARepoError(errors.New("fatal: not a git repository (or any parent)")) {
		t.Error("should detect 'not a git repository'")
	}

	if !isNotARepoError(errors.New("git: command not found")) {
		t.Error("should detect 'not found'")
	}

	if isNotARepoError(errors.New("some other failure")) {
		t.Error("should not match an unrelated error")
	}

	if isNotARepoError(nil) {
		t.Error("nil is not an error")
	}
}

func TestRepositoryAgainstRealRepo(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed; skipping integration test")
	}

	dir := t.TempDir()
	runGit(t, dir, "init")
	writeAndCommit(t, dir, "a.txt", "one", "First commit")
	writeAndCommit(t, dir, "b.txt", "two", "AB-7: Second commit")

	repo := New(dir, terminal.New(io.Discard), "")

	commits, err := repo.Log(t.Context(), "HEAD~1")
	if err != nil {
		t.Fatalf("log: %v", err)
	}

	if len(commits) != 1 {
		t.Fatalf("expected 1 commit since HEAD~1, got %d", len(commits))
	}

	if commits[0].Topic != "AB-7: Second commit" {
		t.Errorf("topic: got %q", commits[0].Topic)
	}
}

func TestLogRejectsARangeStartThatIsNotACommit(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed; skipping integration test")
	}

	repoDir := t.TempDir()
	runGit(t, repoDir, "init")
	writeAndCommit(t, repoDir, "a.txt", "one", "First commit")

	const (
		unknown = "invalid commit hash: %s. The commit does not exist in the current repository. " +
			"Make sure you're running this command from a git repository"
		malformed = "invalid range start: %s. Must be HEAD, HEAD~N, 7-40 hex characters, or a branch or tag name"
		repoHint  = "Make sure you're running this command from a git repository (current dir: "
	)

	tests := []struct {
		name     string
		dir      string
		ref      string
		want     string
		wantHint bool
	}{
		{name: "unknown short hash", dir: repoDir, ref: "1234567", want: unknown},
		// Git takes any 40 hex characters as a valid name, and does not look for the object.
		{name: "unknown full hash", dir: repoDir, ref: strings.Repeat("1234567890", 4), want: unknown},
		{name: "hash of a tree", dir: repoDir, ref: gitOutput(t, repoDir, "rev-parse", "HEAD^{tree}"), want: unknown},
		{name: "too many ancestors", dir: repoDir, ref: "HEAD~50", want: unknown},
		{name: "badly formed ref", dir: repoDir, ref: "nope; rm -rf", want: malformed},
		{name: "not a git repository", dir: t.TempDir(), ref: "HEAD", want: unknown, wantHint: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var progress strings.Builder

			_, err := New(tt.dir, terminal.New(&progress), "").Log(t.Context(), tt.ref)
			if want := fmt.Sprintf(tt.want, tt.ref); err == nil || err.Error() != want {
				t.Errorf("got error %v, want %q", err, want)
			}

			if got := strings.Contains(progress.String(), repoHint); got != tt.wantHint {
				t.Errorf("repository hint shown = %v, want %v; progress:\n%s", got, tt.wantHint, progress.String())
			}
		})
	}
}

func TestIsValidRefName(t *testing.T) {
	valid := []string{"master", "main", "origin/main", "release/2.1", "v1.0.0", "a", "v1.2.3-rc.1", "feature/a.b"}
	// An argument starting with "-" would be read by git as an option, not a ref;
	// the rest are shapes `git check-ref-format` rejects.
	invalid := []string{
		"", "-", "--upload-pack=evil", "-b", "origin/main; rm -rf /", "with space", "/leading",
		"bad..ref", "release//2.1", "release/.hidden", "trailing/", "trailing.", "main.lock", "release.lock/2.1",
	}

	for _, ref := range valid {
		if !IsValidRefName(ref) {
			t.Errorf("expected %q to be valid", ref)
		}
	}

	for _, ref := range invalid {
		if IsValidRefName(ref) {
			t.Errorf("expected %q to be invalid", ref)
		}
	}
}

// setUpCherryPickedRelease builds the workflow this feature exists for: a fix
// lands on develop, is cherry-picked out to the release branch, and ships from
// there while develop keeps moving. It returns the range start and leaves HEAD
// on develop.
//
// The commit that ends up inside the develop range is the *original*. Git wrote
// the `cherry picked from commit …` trailer on the copy over on master, so
// nothing in the range itself records that the change already shipped.
func setUpCherryPickedRelease(t *testing.T, dir string) (rangeStart string) {
	t.Helper()

	runGit(t, dir, "init", "-b", "master")
	writeAndCommit(t, dir, "base.txt", "base", "Base commit")
	rangeStart = headHash(t, dir)

	runGit(t, dir, "checkout", "-b", "develop")
	writeAndCommit(t, dir, "fix.txt", "fix", "AB-1: urgent fix")
	original := headHash(t, dir)
	writeAndCommit(t, dir, "feature.txt", "feature", "AB-2: unrelated new work")

	runGit(t, dir, "checkout", "master")
	runGit(t, dir, "cherry-pick", "-x", original)
	runGit(t, dir, "checkout", "develop")

	return rangeStart
}

func TestLogMarksCommitsTheReleaseBranchAlreadyTook(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed; skipping integration test")
	}

	dir := t.TempDir()
	rangeStart := setUpCherryPickedRelease(t, dir)

	commits, err := New(dir, terminal.New(io.Discard), "master").Log(context.Background(), rangeStart)
	if err != nil {
		t.Fatalf("log: %v", err)
	}

	// The evidence names the copy on master, which carries the trailer.
	copyOnMaster := gitOutput(t, dir, "rev-parse", "master")

	want := map[string][]commit.ShippedEvidence{
		"AB-1: urgent fix":         {evidence(commit.ShippedRefTrailer, copyOnMaster, "master")},
		"AB-2: unrelated new work": nil,
	}

	assertEvidence(t, commits, want)
}

// TestLogMatchesAShortHashOnTheShippedRef: a hand-written trailer can name the
// original by a short hash. Naming it by its full hash too adds no second entry.
func TestLogMatchesAShortHashOnTheShippedRef(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed; skipping integration test")
	}

	dir := t.TempDir()
	rangeStart := setUpCherryPickedRelease(t, dir)
	original := gitOutput(t, dir, "rev-parse", "develop~1")

	for name, trailers := range map[string]string{
		"short":          "(cherry picked from commit " + original[:7] + ")",
		"short and full": "(cherry picked from commit " + original[:12] + ")\n(cherry picked from commit " + original + ")",
	} {
		t.Run(name, func(t *testing.T) {
			runGit(t, dir, "checkout", "master")
			runGit(t, dir, "commit", "--amend", "-m", "AB-1: urgent fix\n\n"+trailers)
			runGit(t, dir, "checkout", "develop")

			commits, err := New(dir, terminal.New(io.Discard), "master").Log(t.Context(), rangeStart)
			if err != nil {
				t.Fatalf("log: %v", err)
			}

			copyOnMaster := gitOutput(t, dir, "rev-parse", "master")

			assertEvidence(t, commits, map[string][]commit.ShippedEvidence{
				"AB-1: urgent fix":         {evidence(commit.ShippedRefTrailer, copyOnMaster, "master")},
				"AB-2: unrelated new work": nil,
			})
		})
	}
}

// TestLogMatchesAShortHashInsideTheRange: the copy was adapted, so its patch id
// differs and the short-hash trailer is the only link between the two commits.
func TestLogMatchesAShortHashInsideTheRange(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed; skipping integration test")
	}

	dir := t.TempDir()
	runGit(t, dir, "init")
	writeAndCommit(t, dir, "base.txt", "base", "Base commit")
	rangeStart := headHash(t, dir)
	writeAndCommit(t, dir, "a.txt", "a", "fix: original")
	original := headHash(t, dir)
	writeAndCommit(t, dir, "b.txt", "adapted", "fix: copy\n\n(cherry picked from commit "+original[:7]+")")

	commits, err := New(dir, terminal.New(io.Discard), "").Log(t.Context(), rangeStart)
	if err != nil {
		t.Fatalf("log: %v", err)
	}

	assertEvidence(t, commits, map[string][]commit.ShippedEvidence{
		"fix: original": {evidence(commit.XTrailer, headHash(t, dir), "")},
		"fix: copy":     {evidence(commit.XTrailer, original, "")},
	})
}

// TestLogIgnoresAShortHashThatIsABranchName: git reads the name as the branch,
// so the trailer does not name the branch's commit.
func TestLogIgnoresAShortHashThatIsABranchName(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed; skipping integration test")
	}

	dir := t.TempDir()
	runGit(t, dir, "init")
	writeAndCommit(t, dir, "base.txt", "base", "Base commit")
	rangeStart := headHash(t, dir)
	writeAndCommit(t, dir, "a.txt", "a", "feat: a")
	runGit(t, dir, "branch", rangeStart[:7])
	writeAndCommit(t, dir, "b.txt", "b", "fix: b\n\n(cherry picked from commit "+rangeStart[:7]+")")

	commits, err := New(dir, terminal.New(io.Discard), "").Log(t.Context(), rangeStart)
	if err != nil {
		t.Fatalf("log: %v", err)
	}

	assertEvidence(t, commits, map[string][]commit.ShippedEvidence{"feat: a": nil, "fix: b": nil})
}

// evidence builds the entry the adapter is expected to record.
func evidence(method commit.EvidenceMethod, hash, ref string) commit.ShippedEvidence {
	return commit.ShippedEvidence{Method: method, Hash: hash, ShortHash: hash[:7], Ref: ref}
}

// assertEvidence checks that the range holds exactly the commits in want, by
// topic, and that each carries exactly the evidence listed for it.
func assertEvidence(t *testing.T, commits []commit.Commit, want map[string][]commit.ShippedEvidence) {
	t.Helper()

	if len(commits) != len(want) {
		t.Fatalf("expected %d commits in the range, got %v", len(want), topics(commits))
	}

	for _, c := range commits {
		expected, known := want[c.Topic]
		if !known {
			t.Errorf("unexpected commit in range: %q", c.Topic)

			continue
		}

		if !slices.Equal(c.ShippedEvidence, expected) {
			t.Errorf("%q: ShippedEvidence = %+v, want %+v", c.Topic, c.ShippedEvidence, expected)
		}

		if c.IsAlreadyShipped() != (len(expected) > 0) {
			t.Errorf("%q: IsAlreadyShipped = %v, want %v", c.Topic, c.IsAlreadyShipped(), len(expected) > 0)
		}
	}
}

// TestLogWithoutAUsableShippedRef proves the feature is inert rather than noisy
// when there is no release branch to read: no ref, a ref that does not exist,
// and a ref shaped like a git option all leave every commit unflagged.
func TestLogWithoutAUsableShippedRef(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed; skipping integration test")
	}

	for name, ref := range map[string]string{
		"no ref":             "",
		"ref does not exist": "no-such-branch",
		"ref is an option":   "--upload-pack=evil",
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			rangeStart := setUpCherryPickedRelease(t, dir)

			commits, err := New(dir, terminal.New(io.Discard), ref).Log(context.Background(), rangeStart)
			if err != nil {
				t.Fatalf("log: %v", err)
			}

			for _, c := range commits {
				if c.IsAlreadyShipped() {
					t.Errorf("%q: flagged already shipped with no usable release ref", c.Topic)
				}
			}
		})
	}
}

// setUpDuplicateInRange builds the other shape of the same workflow: the fix is
// applied to the release branch directly, ahead of the release, and develop is
// merged in afterwards. Both copies of the change therefore sit inside one
// range, which is read from the release branch.
//
// withTrailer picks which evidence the range carries. With `-x` the copy names
// the original outright; without it the two commits are linked by nothing but
// identical content.
func setUpDuplicateInRange(t *testing.T, dir string, withTrailer bool) (rangeStart string) {
	t.Helper()

	runGit(t, dir, "init", "-b", "master")
	writeAndCommit(t, dir, "base.txt", "base", "Base commit")
	rangeStart = headHash(t, dir)

	runGit(t, dir, "checkout", "-b", "develop")
	writeAndCommit(t, dir, "fix.txt", "fix", "AB-1: urgent fix")
	original := headHash(t, dir)
	writeAndCommit(t, dir, "feature.txt", "feature", "AB-2: unrelated new work")

	runGit(t, dir, "checkout", "master")
	// Master has to move on its own before the pick. Otherwise the copy would
	// share a parent, a tree, a message and a timestamp with the original and git
	// would hand back the very same commit object — no duplicate to detect.
	writeAndCommit(t, dir, "prep.txt", "prep", "AB-3: release prep")

	if withTrailer {
		runGit(t, dir, "cherry-pick", "-x", original)
	} else {
		runGit(t, dir, "cherry-pick", original)
	}

	// The merge brings the original over, so master now holds both copies.
	runGit(t, dir, "merge", "--no-ff", "-m", "Merge branch 'develop'", "develop")

	return rangeStart
}

// TestLogMarksDuplicatesInsideTheRange covers the release-branch reading:
// the copy applied to master directly and the original that arrives with the
// merge are both flagged, so their issue has nothing left to ship. Unrelated
// work in the same range is untouched.
func TestLogMarksDuplicatesInsideTheRange(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed; skipping integration test")
	}

	for name, withTrailer := range map[string]bool{
		"cherry-picked with -x":    true,
		"cherry-picked without -x": false,
	} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			rangeStart := setUpDuplicateInRange(t, dir, withTrailer)

			commits, err := New(dir, terminal.New(io.Discard), "master").Log(context.Background(), rangeStart)
			if err != nil {
				t.Fatalf("log: %v", err)
			}

			// The merge's first parent is the copy picked onto master; the
			// original is develop's parent commit.
			copyOnMaster := gitOutput(t, dir, "rev-parse", "master^1")
			original := gitOutput(t, dir, "rev-parse", "develop~1")

			var copyEvidence, originalEvidence []commit.ShippedEvidence
			if withTrailer {
				// Master's history holds the trailer naming the original, and
				// the trailer also links the two copies inside the range.
				originalEvidence = append(originalEvidence,
					evidence(commit.ShippedRefTrailer, copyOnMaster, "master"),
					evidence(commit.XTrailer, copyOnMaster, ""))
				copyEvidence = append(copyEvidence, evidence(commit.XTrailer, original, ""))
			}

			// The two copies carry the identical change either way.
			originalEvidence = append(originalEvidence, evidence(commit.PatchID, copyOnMaster, ""))
			copyEvidence = append(copyEvidence, evidence(commit.PatchID, original, ""))

			byHash := map[string][]commit.ShippedEvidence{original: originalEvidence, copyOnMaster: copyEvidence}

			var fixes int

			for _, c := range commits {
				if c.Topic != "AB-1: urgent fix" {
					// A merge carries no diff of its own, so it can never pair
					// with anything, and the other work is unrelated.
					if c.IsAlreadyShipped() {
						t.Errorf("%q: flagged already shipped", c.Topic)
					}

					continue
				}

				fixes++

				if want := byHash[c.CanonicalHash]; !slices.Equal(c.ShippedEvidence, want) {
					t.Errorf("%s: ShippedEvidence = %+v, want %+v", c.Hash, c.ShippedEvidence, want)
				}
			}

			if fixes != 2 {
				t.Fatalf("expected both copies of the fix in the range, got %d", fixes)
			}
		})
	}
}

func TestLogReturnsCommitsOldestFirst(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed; skipping integration test")
	}

	dir := t.TempDir()
	runGit(t, dir, "init")
	writeAndCommit(t, dir, "base.txt", "base", "Base commit")
	rangeStart := headHash(t, dir)
	writeAndCommit(t, dir, "a.txt", "a", "feat: a")
	writeAndCommit(t, dir, "b.txt", "b", "fix: b")
	writeAndCommit(t, dir, "c.txt", "c", "chore: c")

	commits, err := New(dir, terminal.New(io.Discard), "").Log(context.Background(), rangeStart)
	if err != nil {
		t.Fatalf("log: %v", err)
	}

	if got, want := topics(commits), []string{"feat: a", "fix: b", "chore: c"}; !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

// TestLogIgnoresARevertedAndReappliedChange: the reapply carries the original's
// exact diff, so the two share a patch id, yet nothing shipped twice.
func TestLogIgnoresARevertedAndReappliedChange(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed; skipping integration test")
	}

	dir := t.TempDir()
	runGit(t, dir, "init")
	writeAndCommit(t, dir, "base.txt", "base", "Base commit")
	rangeStart := headHash(t, dir)
	writeAndCommit(t, dir, "a.txt", "a", "feat: A")
	runGit(t, dir, "revert", "--no-edit", "HEAD")
	runGit(t, dir, "revert", "--no-edit", "HEAD")

	commits, err := New(dir, terminal.New(io.Discard), "").Log(context.Background(), rangeStart)
	if err != nil {
		t.Fatalf("log: %v", err)
	}

	if len(commits) != 3 {
		t.Fatalf("expected 3 commits, got %v", topics(commits))
	}

	for _, c := range commits {
		if c.IsAlreadyShipped() {
			t.Errorf("%q: flagged already shipped", c.Topic)
		}
	}
}

// TestLogIgnoresARevertThatNamesAShortHash: `git revert --reference` names the
// reverted commit by a short hash, and the reapplied change is still no copy.
func TestLogIgnoresARevertThatNamesAShortHash(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed; skipping integration test")
	}

	dir := t.TempDir()
	runGit(t, dir, "init")
	writeAndCommit(t, dir, "base.txt", "base", "Base commit")
	rangeStart := headHash(t, dir)
	writeAndCommit(t, dir, "a.txt", "a", "feat: A")
	original := headHash(t, dir)
	runGit(t, dir, "revert", "--no-edit", "HEAD")
	runGit(t, dir, "commit", "--amend", "-m", "revert: A\n\nThis reverts commit "+original[:7]+" (feat: A, 2026-01-01).")
	writeAndCommit(t, dir, "a.txt", "a", "feat: A again")

	commits, err := New(dir, terminal.New(io.Discard), "").Log(t.Context(), rangeStart)
	if err != nil {
		t.Fatalf("log: %v", err)
	}

	assertEvidence(t, commits, map[string][]commit.ShippedEvidence{
		"feat: A": nil, "revert: A": nil, "feat: A again": nil,
	})
}

// setUpTaggedRemote builds a repository with a local bare remote "origin" and
// two pushed release tags on master, v1.0.0 (lightweight) and v1.1.0
// (annotated), then one more commit after v1.1.0.
func setUpTaggedRemote(t *testing.T) (dir string) {
	t.Helper()

	remote := t.TempDir()
	runGit(t, remote, "init", "--bare")

	dir = t.TempDir()
	runGit(t, dir, "init", "-b", "master")
	runGit(t, dir, "remote", "add", "origin", remote)
	writeAndCommit(t, dir, "a.txt", "a", "feat: a")
	runGit(t, dir, "tag", "v1.0.0")
	writeAndCommit(t, dir, "b.txt", "b", "feat: b")
	runGit(t, dir, "tag", "-a", "v1.1.0", "-m", "v1.1.0")
	writeAndCommit(t, dir, "c.txt", "c", "feat: c")
	runGit(t, dir, "push", "origin", "master", "--tags")

	return dir
}

func TestNewestReachableTag(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed; skipping integration test")
	}

	t.Run("newest tag", func(t *testing.T) {
		dir := setUpTaggedRemote(t)

		tag, hash, err := NewestReachableTag(t.Context(), dir, "")
		if err != nil || tag != "v1.1.0" {
			t.Fatalf("got %q, %v; want v1.1.0", tag, err)
		}

		commits, err := New(dir, terminal.New(io.Discard), "").Log(t.Context(), hash)
		if err != nil {
			t.Fatalf("log: %v", err)
		}

		if got := topics(commits); !slices.Equal(got, []string{"feat: c"}) {
			t.Errorf("range from %s: got %v", hash, got)
		}
	})

	t.Run("tag on a sibling branch is skipped", func(t *testing.T) {
		dir := setUpTaggedRemote(t)
		runGit(t, dir, "checkout", "-b", "sibling", "v1.0.0")
		writeAndCommit(t, dir, "s.txt", "s", "feat: sibling")
		runGit(t, dir, "tag", "v2.0.0")
		runGit(t, dir, "push", "origin", "v2.0.0")
		runGit(t, dir, "checkout", "master")

		if tag, _, err := NewestReachableTag(t.Context(), dir, "origin"); err != nil || tag != "v1.1.0" {
			t.Fatalf("got %q, %v; want v1.1.0", tag, err)
		}
	})

	t.Run("no tags", func(t *testing.T) {
		remote := t.TempDir()
		runGit(t, remote, "init", "--bare")

		dir := t.TempDir()
		runGit(t, dir, "init", "-b", "master")
		runGit(t, dir, "remote", "add", "origin", remote)
		writeAndCommit(t, dir, "a.txt", "a", "feat: a")
		runGit(t, dir, "push", "origin", "master")

		if _, _, err := NewestReachableTag(t.Context(), dir, ""); !errors.Is(err, ErrNoRangeStart) {
			t.Fatalf("got %v, want ErrNoRangeStart", err)
		}
	})

	t.Run("remote shaped like an option", func(t *testing.T) {
		if _, _, err := NewestReachableTag(t.Context(), t.TempDir(), "--upload-pack=evil"); err == nil || errors.Is(err, ErrNoRangeStart) {
			t.Fatalf("got %v, want an invalid-remote error", err)
		}
	})

	t.Run("no remote", func(t *testing.T) {
		dir := t.TempDir()
		runGit(t, dir, "init")

		if _, _, err := NewestReachableTag(t.Context(), dir, ""); !errors.Is(err, ErrNoRangeStart) {
			t.Fatalf("got %v, want ErrNoRangeStart", err)
		}
	})
}

func TestLogAcceptsATagAsTheRangeStart(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed; skipping integration test")
	}

	dir := setUpTaggedRemote(t)
	repo := New(dir, terminal.New(io.Discard), "")

	commits, err := repo.Log(context.Background(), "v1.0.0")
	if err != nil {
		t.Fatalf("log: %v", err)
	}

	if got, want := topics(commits), []string{"feat: b", "feat: c"}; !slices.Equal(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

// TestRunPipedEndsWhenTheSecondCommandFails: the first command must not wait
// forever to write more output than the pipe holds.
func TestRunPipedEndsWhenTheSecondCommandFails(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed; skipping integration test")
	}

	dir := t.TempDir()
	runGit(t, dir, "init")
	writeAndCommit(t, dir, "big.txt", strings.Repeat("x", 1<<20), "Base commit")

	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()

	_, err := New(dir, terminal.New(io.Discard), "").
		runPiped(ctx, []string{"cat-file", "blob", "HEAD:big.txt"}, []string{"patch-id", "--no-such-option"})
	if err == nil || ctx.Err() != nil {
		t.Errorf("err = %v, context: %v; want the second command's error before the timeout", err, ctx.Err())
	}
}

// setUpMonorepo builds a repository whose range holds one commit per case that
// matters for selecting commits by folder, and returns the range start.
func setUpMonorepo(t *testing.T, dir string) (rangeStart string) {
	t.Helper()

	runGit(t, dir, "init", "-b", "main")
	writeAndCommit(t, dir, "backend/base.go", "base", "Base commit")
	rangeStart = headHash(t, dir)

	writeAndCommit(t, dir, "backend/api.go", "api", "backend")
	writeAndCommit(t, dir, "backend-old/api.go", "old", "backend-old")
	writeAndCommit(t, dir, "docs/backend/a.md", "a", "docs of the backend")
	writeAndCommit(t, dir, "app[1]*/a.go", "a", "special characters")
	writeAndCommit(t, dir, "app1x/a.go", "b", "matches the special characters as a pattern")
	runGit(t, dir, "commit", "--allow-empty", "-m", "empty")

	for _, project := range []string{"backend", "frontend"} {
		runGit(t, dir, "checkout", "-b", project+"-branch")
		writeAndCommit(t, dir, project+"/branch.go", project, project+" on a branch")
		runGit(t, dir, "checkout", "main")
		runGit(t, dir, "merge", "--no-ff", "-m", "merge "+project, project+"-branch")
	}

	runGit(t, dir, "mv", "backend/api.go", "moved.go")
	runGit(t, dir, "commit", "-m", "move out of the backend")

	return rangeStart
}

func TestLogMarksCommitsOutsideTheWorkdirs(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed; skipping integration test")
	}

	dir := t.TempDir()
	rangeStart := setUpMonorepo(t, dir)

	// The options a user can set in git must not change the selection.
	runGit(t, dir, "config", "log.showRoot", "false")
	runGit(t, dir, "config", "diff.renames", "copies")
	runGit(t, dir, "config", "log.diffMerges", "off")

	backend := []string{"backend", "backend on a branch", "merge backend", "move out of the backend"}

	tests := []struct {
		name     string
		dir      string // the repository directory, relative to the repository root
		workdirs []string
		want     []string
	}{
		{name: "one folder", workdirs: []string{"backend"}, want: backend},
		{name: "a trailing slash", workdirs: []string{"backend/"}, want: backend},
		{name: "a commit in one of two folders", workdirs: []string{"frontend", "docs/backend"}, want: []string{"docs of the backend", "frontend on a branch", "merge frontend"}},
		{name: "special characters are plain text", workdirs: []string{"app[1]*"}, want: []string{"special characters"}},
		{name: "a leading colon is plain text", workdirs: []string{":(glob)**"}, want: []string{}},
		{name: "a folder that never existed", workdirs: []string{"nothing"}, want: []string{}},
		{name: "relative to a repository directory below the root", dir: "docs", workdirs: []string{"../backend"}, want: backend},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			repo := New(filepath.Join(dir, test.dir), terminal.New(io.Discard), "", test.workdirs...)

			commits, err := repo.Log(t.Context(), rangeStart)
			if err != nil {
				t.Fatalf("log: %v", err)
			}

			if len(commits) != 11 {
				t.Errorf("Log returned %d commits, want all 11 of the range", len(commits))
			}

			selected := topics(slices.DeleteFunc(commits, func(c commit.Commit) bool { return c.FilteredOut }))
			slices.Sort(selected)

			if !slices.Equal(selected, test.want) {
				t.Errorf("selected = %q\nwant %q", selected, test.want)
			}
		})
	}

	t.Run("no folder selects every commit", func(t *testing.T) {
		commits, err := New(dir, terminal.New(io.Discard), "").Log(t.Context(), rangeStart)
		if err != nil {
			t.Fatalf("log: %v", err)
		}

		if slices.ContainsFunc(commits, func(c commit.Commit) bool { return c.FilteredOut }) {
			t.Errorf("a commit is filtered out without a folder: %+v", commits)
		}
	})

	t.Run("a folder outside the repository", func(t *testing.T) {
		_, err := New(dir, terminal.New(io.Discard), "", "../other").Log(t.Context(), rangeStart)
		if err == nil || !strings.Contains(err.Error(), "--workdir") || !strings.Contains(err.Error(), "outside repository") {
			t.Errorf("err = %v, want one that names --workdir and says the folder is outside", err)
		}
	})
}

// TestLogSelectsASubmoduleUpdate: the submodule is set to be ignored, which git
// obeys when it compares commits, and it is still a change in its folder.
func TestLogSelectsASubmoduleUpdate(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed; skipping integration test")
	}

	dir := t.TempDir()
	runGit(t, dir, "init")
	writeAndCommit(t, dir, ".gitmodules",
		"[submodule \"lib\"]\n\tpath = backend/lib\n\turl = ../lib\n\tignore = all\n", "Base commit")
	rangeStart := headHash(t, dir)
	runGit(t, dir, "update-index", "--add", "--cacheinfo", "160000,"+rangeStart+",backend/lib")
	runGit(t, dir, "commit", "-m", "update the submodule")

	commits, err := New(dir, terminal.New(io.Discard), "", "backend").Log(t.Context(), rangeStart)
	if err != nil {
		t.Fatalf("log: %v", err)
	}

	if len(commits) != 1 || commits[0].FilteredOut {
		t.Errorf("commits = %+v, want the update, selected", commits)
	}
}

// TestLogReadsWorkdirsAsPlainTextInAnyEnvironment: git refuses to read a folder
// as plain text while one of these variables asks for a different reading.
func TestLogReadsWorkdirsAsPlainTextInAnyEnvironment(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed; skipping integration test")
	}

	dir := t.TempDir()
	runGit(t, dir, "init")
	writeAndCommit(t, dir, "base.txt", "base", "Base commit")
	rangeStart := headHash(t, dir)
	writeAndCommit(t, dir, "backend/a.go", "a", "backend")

	for _, name := range []string{"GIT_ICASE_PATHSPECS", "GIT_GLOB_PATHSPECS"} {
		t.Run(name, func(t *testing.T) {
			t.Setenv(name, "1")

			for folder, filteredOut := range map[string]bool{"backend": false, "BACKEND": true, "back*": true} {
				commits, err := New(dir, terminal.New(io.Discard), "", folder).Log(t.Context(), rangeStart)
				if err != nil {
					t.Fatalf("log: %v", err)
				}

				if len(commits) != 1 || commits[0].FilteredOut != filteredOut {
					t.Errorf("%s: commits = %+v, want one with FilteredOut = %v", folder, commits, filteredOut)
				}
			}
		})
	}
}

// TestLogKeepsEvidenceOutsideTheWorkdirs: the copy that proves a commit shipped
// can be in a folder that is not selected, in the range or on the shipped ref.
func TestLogKeepsEvidenceOutsideTheWorkdirs(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed; skipping integration test")
	}

	dir := t.TempDir()
	runGit(t, dir, "init", "-b", "main")
	writeAndCommit(t, dir, "base.txt", "base", "Base commit")
	rangeStart := headHash(t, dir)
	writeAndCommit(t, dir, "backend/fix.go", "fix", "fix: original")
	original := headHash(t, dir)
	trailer := "\n\n(cherry picked from commit " + original + ")"
	writeAndCommit(t, dir, "frontend/fix.go", "adapted", "fix: copy"+trailer)
	copyInRange := headHash(t, dir)

	runGit(t, dir, "checkout", "-b", "release", rangeStart)
	writeAndCommit(t, dir, "frontend/fix.go", "released", "fix: released copy"+trailer)
	copyOnRelease := headHash(t, dir)
	runGit(t, dir, "checkout", "main")

	commits, err := New(dir, terminal.New(io.Discard), "release", "backend").Log(t.Context(), rangeStart)
	if err != nil {
		t.Fatalf("log: %v", err)
	}

	assertEvidence(t, commits, map[string][]commit.ShippedEvidence{
		"fix: original": {
			evidence(commit.ShippedRefTrailer, copyOnRelease, "release"),
			evidence(commit.XTrailer, copyInRange, ""),
		},
		"fix: copy": {evidence(commit.XTrailer, original, "")},
	})

	if commits[0].FilteredOut || !commits[1].FilteredOut {
		t.Errorf("filtered out = %v, %v; want only the copy", commits[0].FilteredOut, commits[1].FilteredOut)
	}
}

// topics returns the commits' subjects in order.
func topics(commits []commit.Commit) []string {
	out := make([]string, 0, len(commits))
	for _, c := range commits {
		out = append(out, c.Topic)
	}

	return out
}

// headHash returns the full hash of the repository's current HEAD.
func headHash(t *testing.T, dir string) string {
	t.Helper()

	return gitOutput(t, dir, "rev-parse", "HEAD")
}

// gitOutput runs a git command in dir and returns its trimmed stdout.
func gitOutput(t *testing.T, dir string, args ...string) string {
	t.Helper()

	cmd := exec.CommandContext(t.Context(), "git", args...)
	cmd.Dir = dir

	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git %v failed: %v", args, err)
	}

	return strings.TrimSpace(string(out))
}

// runGit runs a git command in dir with a fixed identity, failing the test on
// error.
func runGit(t *testing.T, dir string, args ...string) {
	t.Helper()

	full := append([]string{
		"-c", "user.email=test@example.com",
		"-c", "user.name=Test User",
		"-c", "commit.gpgsign=false",
	}, args...)
	cmd := exec.CommandContext(t.Context(), "git", full...)

	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v failed: %v\n%s", args, err, out)
	}
}

// writeAndCommit writes a file, creating its folder when needed, and commits it.
func writeAndCommit(t *testing.T, dir, name, content, message string) {
	t.Helper()

	path := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatalf("create folder: %v", err)
	}

	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write file: %v", err)
	}

	runGit(t, dir, "add", name)
	runGit(t, dir, "commit", "-m", message)
}
