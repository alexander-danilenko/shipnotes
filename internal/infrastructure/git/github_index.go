package git

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
)

// pullRequestRef matches one line of `git ls-remote <remote> 'refs/pull/*/head'`:
// "<hash>\trefs/pull/<number>/head". GitHub publishes one such ref for every
// pull request, open, closed or merged.
var pullRequestRef = regexp.MustCompile(`^[0-9a-f]{40}\trefs/pull/(\d+)/head$`)

// hashLike matches what may be passed to git as a commit hash: 7 to 40
// lowercase hex characters. Anything else is never handed to git.
var hashLike = regexp.MustCompile(`^[0-9a-f]{7,40}$`)

// GithubIndex tells which pull requests and commits exist on the GitHub
// repository, using only git (notes.GithubIndex). Build one with NewGithubIndex.
type GithubIndex struct {
	dir    string
	remote string // the local remote that points at the GitHub repository, or ""
	url    string // the repository URL to ask when no local remote points at it
}

// NewGithubIndex returns an index for the repository in dir. remote is the name
// of the local remote that points at the GitHub repository; when there is none,
// pass "" and the repository's URL instead. Without a remote, pull requests are
// still read from the URL, but no commit can be confirmed: only a remote's
// fetched branches show which commits GitHub has.
func NewGithubIndex(dir, remote, url string) *GithubIndex {
	return &GithubIndex{dir: dir, remote: remote, url: url}
}

// PullRequests returns the number of every pull request the GitHub repository
// publishes. It runs one `git ls-remote`; a failure (no network, no access) is
// returned as an error rather than treated as "no pull requests".
func (g *GithubIndex) PullRequests(ctx context.Context) (map[int]bool, error) {
	target := g.remote
	if target == "" {
		target = g.url
	}

	// A target shaped like an option would be read by git as one.
	if target == "" || strings.HasPrefix(target, "-") {
		return nil, fmt.Errorf("invalid GitHub repository %q for reading pull requests", target)
	}

	output, err := gitNoPrompt(ctx, g.dir, "ls-remote", target, "refs/pull/*/head")
	if err != nil {
		return nil, fmt.Errorf("could not list the pull requests on %s: %w", target, err)
	}

	found := map[int]bool{}

	for line := range strings.SplitSeq(output, "\n") {
		match := pullRequestRef.FindStringSubmatch(strings.TrimSpace(line))
		if match == nil {
			continue
		}

		if number, err := strconv.Atoi(match[1]); err == nil {
			found[number] = true
		}
	}

	return found, nil
}

// Commits maps each short hash that names a commit on the GitHub repository to
// its full hash. A commit counts when a fetched branch of the GitHub remote
// (refs/remotes/<remote>/...) contains it, so a commit only pushed by someone
// else and not yet fetched is not confirmed. An ambiguous or unknown hash is
// left out, never an error.
func (g *GithubIndex) Commits(ctx context.Context, shortHashes []string) (map[string]string, error) {
	found := map[string]string{}
	if g.remote == "" || !IsValidRefName(g.remote) {
		return found, nil
	}

	for _, short := range shortHashes {
		if !hashLike.MatchString(short) {
			continue
		}

		// "^{commit}" makes git refuse a hash that names a file or tree.
		full, err := gitIn(ctx, g.dir, "rev-parse", "--verify", "--quiet", short+"^{commit}")
		if err != nil {
			continue
		}

		full = strings.TrimSpace(full)

		branches, err := gitIn(ctx, g.dir, "for-each-ref", "--count=1", "--contains", full,
			"--format=%(refname)", "refs/remotes/"+g.remote+"/")
		if err != nil || strings.TrimSpace(branches) == "" {
			continue
		}

		found[short] = full
	}

	return found, nil
}

// gitNoPrompt runs `git <args...>` in dir like gitIn, but with terminal
// prompts turned off, so a remote that asks for a password fails at once
// instead of waiting for input nobody will type.
func gitNoPrompt(ctx context.Context, dir string, args ...string) (string, error) {
	//nolint:gosec // G204: the program is always "git"; callers check every remote argument.
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir

	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")

	out, err := cmd.Output()

	return string(out), err
}
