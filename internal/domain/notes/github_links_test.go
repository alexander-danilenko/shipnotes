package notes_test

import (
	"context"
	"errors"
	"regexp"
	"slices"
	"testing"

	"github.com/alexander-danilenko/shipnotes/internal/domain/commit"
	"github.com/alexander-danilenko/shipnotes/internal/domain/notes"
	"github.com/alexander-danilenko/shipnotes/internal/domain/parser"
)

const repoURL = "https://github.com/acme/widgets"

// fakeIndex answers like GitHub: it knows some pull-request numbers and maps
// some short hashes to full ones, and remembers what it was asked.
type fakeIndex struct {
	pullRequests map[int]bool
	commits      map[string]string
	err          error

	pullRequestCalls int
	askedHashes      [][]string
}

func (f *fakeIndex) PullRequests(context.Context) (map[int]bool, error) {
	f.pullRequestCalls++

	return f.pullRequests, f.err
}

func (f *fakeIndex) Commits(_ context.Context, shortHashes []string) (map[string]string, error) {
	f.askedHashes = append(f.askedHashes, shortHashes)

	found := map[string]string{}

	for _, short := range shortHashes {
		if full, ok := f.commits[short]; ok {
			found[short] = full
		}
	}

	return found, f.err
}

func linkSettings(pullRequests, hashes bool) notes.Settings {
	return notes.Settings{
		Coordinates:             notes.Coordinates{GithubBaseURL: repoURL},
		ReplacePullRequestLinks: pullRequests,
		ReplaceHashLinks:        hashes,
	}
}

func buildWithIndex(
	t *testing.T, index notes.GithubIndex, settings notes.Settings, commits ...commit.Commit,
) notes.ReleaseNotes {
	t.Helper()

	model, err := notes.NewBuilder(nil, index, &warnRecorder{}, settings).Build(context.Background(), commits, nil)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}

	return model
}

const fullHash = "abc1234def5678901234567890abcdef12345678"

func TestReplacesExistingPullRequestReferencesOnly(t *testing.T) {
	index := &fakeIndex{pullRequests: map[int]bool{1234: true}}

	model := buildWithIndex(t, index, linkSettings(true, false), mkCommit("a1", "fix: login timeout (#1234) (#12)"))

	want := "fix: login timeout [(#1234)](" + repoURL + "/pull/1234) (#12)"
	assertEqual(t, "topic", model.Commits["a1"].Topic, want)
	assertEqual(t, "body", model.Commits["a1"].Body, want)
	assertEqual(t, "pull_requests", model.Commits["a1"].PullRequests, []notes.PullRequest{
		{Number: 1234, URL: repoURL + "/pull/1234"},
		{Number: 12, URL: repoURL + "/pull/12"},
	})
}

func TestReplacesHashesThatExistOnTheRemoteOnly(t *testing.T) {
	index := &fakeIndex{commits: map[string]string{"abc1234": fullHash}}
	c := mkCommit("a1", `Revert "feat: x"`)
	c.Message = c.Topic + "\n\nThis reverts commit abc1234. Not a hash: deadbeef."

	model := buildWithIndex(t, index, linkSettings(false, true), c)

	want := c.Topic + "\n\nThis reverts commit [abc1234](" + repoURL + "/commit/" + fullHash + "). Not a hash: deadbeef."
	assertEqual(t, "body", model.Commits["a1"].Body, want)
	assertEqual(t, "asked hashes", index.askedHashes, [][]string{{"abc1234", "deadbeef"}})
}

func TestFullHashKeepsItsWrittenText(t *testing.T) {
	index := &fakeIndex{commits: map[string]string{fullHash: fullHash}}
	c := mkCommit("a1", "fix: y")
	c.Message = "fix: y\n\n(cherry picked from commit " + fullHash + ")"

	model := buildWithIndex(t, index, linkSettings(false, true), c)

	want := "fix: y\n\n(cherry picked from commit [" + fullHash + "](" + repoURL + "/commit/" + fullHash + "))"
	assertEqual(t, "body", model.Commits["a1"].Body, want)
}

func TestLeavesURLsAndExistingLinksAlone(t *testing.T) {
	index := &fakeIndex{pullRequests: map[int]bool{7: true}, commits: map[string]string{"abc1234": fullHash}}
	c := mkCommit("a1", "docs: links")
	c.Message = "docs: links\n\nSee https://github.com/acme/widgets/commit/abc1234 and [(#7)](https://x.test/7)."

	model := buildWithIndex(t, index, linkSettings(true, true), c)

	assertEqual(t, "body", model.Commits["a1"].Body, c.Message)
}

func TestPullRequestLinkIsNotRelinkedAsAHash(t *testing.T) {
	// A seven-digit pull-request number is also a valid short hash.
	index := &fakeIndex{pullRequests: map[int]bool{1234567: true}, commits: map[string]string{"1234567": fullHash}}

	model := buildWithIndex(t, index, linkSettings(true, true), mkCommit("a1", "feat: z (#1234567)"))

	assertEqual(t, "topic", model.Commits["a1"].Topic, "feat: z [(#1234567)]("+repoURL+"/pull/1234567)")
}

func TestParsersMatchTheOriginalText(t *testing.T) {
	index := &fakeIndex{pullRequests: map[int]bool{1234: true}}
	settings := linkSettings(true, false)
	settings.Groups = []string{"Merged PRs"}
	settings.Rules = []parser.Rule{{
		Subject: []*regexp.Regexp{mustRegex(t, `/\(#\d+\)$/`)},
		Actions: []parser.Action{{Kind: parser.AddGroup, Group: "Merged PRs"}},
	}}

	model := buildWithIndex(t, index, settings, mkCommit("a1", "feat: w (#1234)"))

	assertEqual(t, "groups", model.Commits["a1"].Groups, []string{"Merged PRs"})
}

func TestIndexIsAskedOnceForTheWholeRange(t *testing.T) {
	index := &fakeIndex{pullRequests: map[int]bool{1: true, 2: true}}

	buildWithIndex(t, index, linkSettings(true, true),
		mkCommit("a1", "feat: a (#1)"), mkCommit("b2", "feat: b (#2)"))

	assertEqual(t, "pull request calls", index.pullRequestCalls, 1)
	assertEqual(t, "hash calls", len(index.askedHashes), 0) // no hash-like words in the range
}

func TestNoIndexCallsWhenFlagsAreOff(t *testing.T) {
	index := &fakeIndex{pullRequests: map[int]bool{1: true}, commits: map[string]string{"abc1234": fullHash}}

	model := buildWithIndex(t, index, linkSettings(false, false), mkCommit("a1", "feat: a (#1) abc1234"))

	assertEqual(t, "topic", model.Commits["a1"].Topic, "feat: a (#1) abc1234")
	assertEqual(t, "calls", index.pullRequestCalls+len(index.askedHashes), 0)
}

func TestSkippedCommitsAreNotLookedUp(t *testing.T) {
	index := &fakeIndex{}
	settings := linkSettings(false, true)
	settings.Rules = []parser.Rule{skipRule(t, "/^chore/")}

	buildWithIndex(t, index, settings, mkCommit("a1", "chore: bump abc1234"), mkCommit("b2", "feat: x cafe1234"))

	if len(index.askedHashes) != 1 || !slices.Equal(index.askedHashes[0], []string{"cafe1234"}) {
		t.Errorf("asked hashes = %v, want only the kept commit's [cafe1234]", index.askedHashes)
	}
}

func TestIndexErrorIsReturned(t *testing.T) {
	index := &fakeIndex{err: errors.New("ls-remote failed")}

	_, err := notes.NewBuilder(nil, index, &warnRecorder{}, linkSettings(true, false)).
		Build(context.Background(), []commit.Commit{mkCommit("a1", "feat: a (#1)")}, nil)
	if err == nil || err.Error() != "ls-remote failed" {
		t.Errorf("err = %v, want the index error", err)
	}
}
