package git

import (
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"
)

// setUpPullRequestRemote builds a repository whose bare remote "origin" holds
// master plus the pull-request refs GitHub would publish for #7 and #12, and one
// more local commit that was never pushed. It returns the repository, the
// pushed commit and the local-only commit.
func setUpPullRequestRemote(t *testing.T) (dir, pushed, localOnly string) {
	t.Helper()

	remote := t.TempDir()
	runGit(t, remote, "init", "--bare")

	dir = t.TempDir()
	runGit(t, dir, "init", "-b", "master")
	runGit(t, dir, "remote", "add", "origin", remote)
	writeAndCommit(t, dir, "a.txt", "a", "feat: a")
	runGit(t, dir, "push", "origin", "master")
	runGit(t, dir, "push", "origin", "HEAD:refs/pull/7/head", "HEAD:refs/pull/12/head")
	pushed = headHash(t, dir)

	writeAndCommit(t, dir, "b.txt", "b", "feat: b")
	localOnly = headHash(t, dir)

	return dir, pushed, localOnly
}

func TestGithubIndexPullRequests(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed; skipping integration test")
	}

	dir, _, _ := setUpPullRequestRemote(t)

	got, err := NewGithubIndex(dir, "origin", "").PullRequests(t.Context())
	if err != nil {
		t.Fatalf("PullRequests: %v", err)
	}

	if want := map[int]bool{7: true, 12: true}; !reflect.DeepEqual(got, want) {
		t.Errorf("PullRequests = %v, want %v", got, want)
	}
}

func TestGithubIndexPullRequestsWithoutPullRefs(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed; skipping integration test")
	}

	dir := setUpTaggedRemote(t)

	got, err := NewGithubIndex(dir, "origin", "").PullRequests(t.Context())
	if err != nil || len(got) != 0 {
		t.Errorf("PullRequests = %v, %v; want an empty set and no error", got, err)
	}
}

func TestGithubIndexPullRequestsByURL(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed; skipping integration test")
	}

	dir, _, _ := setUpPullRequestRemote(t)
	remoteURL := gitOutput(t, dir, "remote", "get-url", "origin")

	got, err := NewGithubIndex(dir, "", remoteURL).PullRequests(t.Context())
	if err != nil || !got[7] {
		t.Errorf("PullRequests by URL = %v, %v; want #7 found", got, err)
	}
}

func TestGithubIndexPullRequestsUnreachable(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed; skipping integration test")
	}

	dir, _, _ := setUpPullRequestRemote(t)
	missing := filepath.Join(t.TempDir(), "no-such-repo")

	if _, err := NewGithubIndex(dir, "", missing).PullRequests(t.Context()); err == nil {
		t.Error("PullRequests on a missing repository: want an error, got nil")
	}
}

func TestGithubIndexCommits(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed; skipping integration test")
	}

	dir, pushed, localOnly := setUpPullRequestRemote(t)

	got, err := NewGithubIndex(dir, "origin", "").
		Commits(t.Context(), []string{pushed[:7], pushed, localOnly[:7], "deadbeef", "abc"})
	if err != nil {
		t.Fatalf("Commits: %v", err)
	}

	// The local-only commit is not on the remote; deadbeef names no commit;
	// abc is too short to be a hash.
	want := map[string]string{pushed[:7]: pushed, pushed: pushed}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Commits = %v, want %v", got, want)
	}
}

func TestGithubIndexCommitsWithoutAMatchingRemote(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed; skipping integration test")
	}

	dir, pushed, _ := setUpPullRequestRemote(t)

	got, err := NewGithubIndex(dir, "", "https://github.com/acme/other").Commits(t.Context(), []string{pushed[:7]})
	if err != nil || len(got) != 0 {
		t.Errorf("Commits = %v, %v; want none confirmed when no remote matches", got, err)
	}
}
