package cli

import (
	"context"
	"fmt"
	"net/url"

	"github.com/alexander-danilenko/shipnotes/internal/domain/notes"
	"github.com/alexander-danilenko/shipnotes/internal/domain/report"
	"github.com/alexander-danilenko/shipnotes/internal/infrastructure/config"
	"github.com/alexander-danilenko/shipnotes/internal/infrastructure/git"
)

// rangeEndRef is the end of every range: the current checkout.
const rangeEndRef = "HEAD"

// resolver decides the repository context from the config, asking git only
// when the config leaves a value open. The lookups are fields, not direct
// calls, so a test can replace them with fakes and run no git process.
type resolver struct {
	// githubRepository finds the GitHub base URL and the name of the git remote
	// it comes from; both are "" when none resolves. With wantURL set, only a
	// remote that points there counts.
	githubRepository func(ctx context.Context, wantURL string) (baseURL, remote string)

	// defaultBranchRef infers the remote's default branch, such as
	// "origin/main"; it returns "" when none resolves.
	defaultBranchRef func(ctx context.Context) string

	// newestReachableTag finds the newest tag on the remote that HEAD
	// contains, and that tag's object hash. It may reach the network.
	newestReachableTag func(ctx context.Context, remote string) (tag, hash string, err error)

	// commitHash returns the full hash of the commit ref names, or "" when it
	// does not resolve. It records the range's two ends in the notes.
	commitHash func(ctx context.Context, ref string) string
}

// newResolver returns a resolver whose lookups run git in repoDir.
func newResolver(repoDir string) resolver {
	return resolver{
		githubRepository: func(ctx context.Context, wantURL string) (string, string) {
			return git.FindGithubRepository(ctx, repoDir, wantURL)
		},
		defaultBranchRef: func(ctx context.Context) string {
			return git.InferDefaultBranchRef(ctx, repoDir)
		},
		newestReachableTag: func(ctx context.Context, remote string) (string, string, error) {
			return git.NewestReachableTag(ctx, repoDir, remote)
		},
		commitHash: func(ctx context.Context, ref string) string {
			return git.ResolveCommit(ctx, repoDir, ref)
		},
	}
}

// resolve settles the GitHub base URL, then the shipped ref, then the range
// start, and records how the run chose its inputs for the notes.
// requireGitHub is true when the github_markdown_links preprocessor is on: it
// promises links to pages that exist on GitHub, so a missing repository, or
// one not on github.com, is fatal instead of a warning.
//
// The returned context always carries the notices collected so far, even
// with an error, so a warning that came before a fatal error is still shown.
func (r resolver) resolve(
	ctx context.Context, github config.Github, gitConfig config.Git, positionalRef string, requireGitHub bool,
) (repositoryContext, error) {
	var result repositoryContext

	var err error

	result.githubBaseURL, err = r.githubBaseURL(ctx, &result, github, requireGitHub)
	if err != nil {
		return result, err
	}

	result.shippedRef, err = r.shippedRef(ctx, &result, gitConfig.ShippedRef)
	if err != nil {
		return result, err
	}

	result.rangeStart, err = r.rangeStart(ctx, &result, positionalRef, gitConfig)
	if err != nil {
		return result, err
	}

	result.run.RangeEnd = notes.RangeEnd{Ref: rangeEndRef, Hash: r.commitHash(ctx, rangeEndRef)}

	// Only a remote name reaches the notes: a URL typed into git.remote could
	// carry a password.
	if git.IsValidRefName(gitConfig.Remote) {
		result.run.Remote = gitConfig.Remote
	}

	return result, nil
}

// githubBaseURL determines the GitHub web base URL used to build commit and
// pull-request links: github.repo when set, else the repository's git remote.
// It also records the name of the remote that points there, when it looked one up.
//
// An explicit value that cannot be parsed is fatal: the user named a specific
// repository and a typo should not be silently ignored. When nothing
// resolves, the repository is simply absent: a warning, and no links.
func (r resolver) githubBaseURL(
	ctx context.Context, result *repositoryContext, github config.Github, requireGitHub bool,
) (string, error) {
	var baseURL string

	if github.Repo != "" {
		parsed, ok := git.ParseGithubSpec(github.Repo)
		if !ok {
			return "", fmt.Errorf(
				"could not parse github.repo %q: expected a URL, an SSH remote, or \"org/repo\"", github.Repo)
		}

		baseURL = parsed

		// Only the GitHub index needs the remote's name, and the lookup can
		// start an ssh process.
		if requireGitHub {
			_, result.githubRemote = r.githubRepository(ctx, baseURL)
		}
	} else {
		baseURL, result.githubRemote = r.githubRepository(ctx, "")
	}

	if requireGitHub {
		const name = "the github_markdown_links preprocessor"

		if baseURL == "" {
			return "", fmt.Errorf(
				"%s needs a GitHub repository, but none was found via github.repo or the git remote", name)
		}

		if !onGitHub(baseURL) {
			return "", fmt.Errorf("%s needs a repository on github.com, but %s is not", name, baseURL)
		}

		return baseURL, nil
	}

	if baseURL == "" {
		result.warn("No GitHub repository found via github.repo or the git remote; " +
			"commit and pull-request links will be omitted.")

		return "", nil
	}

	// The tool builds GitHub-style "/commit/" and "/pull/" link paths, so
	// another host (GitLab, Bitbucket, GitHub Enterprise) may produce links
	// that do not resolve. The notes are still generated either way.
	if !onGitHub(baseURL) {
		result.warn(fmt.Sprintf(
			"%s is not on github.com; commit and pull-request links use GitHub's URL format "+
				"and may not resolve for this host.", baseURL))
	}

	return baseURL, nil
}

// onGitHub reports whether a repository base URL is hosted on github.com. An
// unparseable URL counts as not on github.com; the base URLs the resolver
// builds are always parseable.
func onGitHub(baseURL string) bool {
	parsed, err := url.Parse(baseURL)

	return err == nil && parsed.Hostname() == "github.com"
}

// shippedRef determines which ref holds already-released work:
// git.shipped_ref, else the repository's default branch.
//
// An explicit value that is not a usable ref name is fatal, for the same
// reason an unparseable github.repo is. When nothing resolves, the feature is
// simply unavailable: a warning, and no already-shipped detection.
func (r resolver) shippedRef(ctx context.Context, result *repositoryContext, ref string) (string, error) {
	if ref != "" {
		if !git.IsValidRefName(ref) {
			return "", fmt.Errorf(
				"could not use git.shipped_ref %q: expected a branch or tag name such as \"origin/main\"", ref)
		}

		result.note(fmt.Sprintf("Reading already-released work from %s.", ref))
		result.run.ShippedRef = notes.ShippedRef{Ref: ref, Source: notes.ShippedRefFromConfig}

		return ref, nil
	}

	ref = r.defaultBranchRef(ctx)
	if ref == "" {
		result.warn("No release branch found via git.shipped_ref or the git remote; " +
			"already-shipped detection is off.")
		result.run.ShippedRef = notes.ShippedRef{Source: notes.ShippedRefNone}

		return "", nil
	}

	result.run.ShippedRef = notes.ShippedRef{Ref: ref, Source: notes.ShippedRefFromDefaultBranch}

	// An inferred ref is a guess, and a wrong guess is silent: the scan simply
	// finds nothing and every already-released commit reads as new work. Say
	// which branch was picked so a repository whose releases go out from
	// somewhere other than its default branch is obvious rather than puzzling.
	result.note(fmt.Sprintf(
		"Reading already-released work from %s (the repository's default branch; set git.shipped_ref to change it).",
		ref))

	return ref, nil
}

// rangeStart picks where the range starts, in precedence order: the
// positional <ref>, then git.last_ref, then the newest tag on the remote that
// HEAD contains. For a tag it returns the object hash, which works even when
// the tag was never fetched locally under its name; the notes record the tag's
// name and the commit that hash peels to.
func (r resolver) rangeStart(
	ctx context.Context, result *repositoryContext, positionalRef string, gitConfig config.Git,
) (string, error) {
	if positionalRef != "" {
		result.run.RangeStart = notes.RangeStart{
			Ref: positionalRef, Hash: r.commitHash(ctx, positionalRef), Source: notes.RangeStartFromArgument,
		}

		return positionalRef, nil
	}

	if gitConfig.LastRef != "" {
		result.run.RangeStart = notes.RangeStart{
			Ref: gitConfig.LastRef, Hash: r.commitHash(ctx, gitConfig.LastRef), Source: notes.RangeStartFromLastRef,
		}

		return gitConfig.LastRef, nil
	}

	tag, hash, err := r.newestReachableTag(ctx, gitConfig.Remote)
	if err != nil {
		return "", err
	}

	result.note("Starting after the last release tag, " + tag + ".")
	result.run.RangeStart = notes.RangeStart{
		Ref: tag, Hash: r.commitHash(ctx, hash), Source: notes.RangeStartFromNewestTag,
	}

	return hash, nil
}

// repositoryContext is what the resolver settled on: the GitHub base URL used
// for links (empty when there is none), the ref that holds already-released
// work (empty when already-shipped detection is off), the commit the range
// starts after, the record of how each was chosen for the notes, and the
// notices to print, in order.
type repositoryContext struct {
	githubBaseURL string
	githubRemote  string // the remote that points at githubBaseURL; "" when none does or none was needed
	shippedRef    string
	rangeStart    string
	run           notes.Run
	notices       []report.Notice
}

func (c *repositoryContext) warn(text string) {
	c.notices = append(c.notices, report.Notice{Severity: report.Warning, Text: text})
}

func (c *repositoryContext) note(text string) {
	c.notices = append(c.notices, report.Notice{Severity: report.Note, Text: text})
}
