package git

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"strings"
)

// schemePrefix matches the "scheme://" at the start of a URL (https://, ssh://,
// git://, …). We use it to tell a real URL from the scp-like SSH shorthand
// ("git@host:org/repo.git"), which has no scheme.
var schemePrefix = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9+.-]*://`)

// validHost matches a plausible hostname or SSH-config alias: it must start with
// an alphanumeric character, which crucially rejects anything beginning with
// "-". That guard prevents a crafted remote URL from smuggling a value like
// "-oProxyCommand=…" into the `ssh -G` argument list (argv flag injection).
var validHost = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

// InferRemoteBaseURL inspects the repository's git remote and derives the web
// base URL from it (e.g. https://github.com/acme/widgets).
//
// It is best-effort: when there is no remote, or its URL cannot be parsed, it
// returns an empty string (and never an error). This lets the tool work with
// zero configuration in the common case while still allowing the user to
// override it with the github.repo key (the --github.repo= flag, or
// SHIPNOTES_GITHUB_REPO).
func InferRemoteBaseURL(ctx context.Context, dir string) string {
	return baseURLFromRemote(ctx, remoteURL(ctx, dir))
}

// remoteNames lists the remotes that name the repository's own GitHub
// repository, in the order they are tried: origin, then upstream.
var remoteNames = []string{"origin", "upstream"}

// MatchingRemote returns the name of the remote ("origin", then "upstream")
// whose URL points at the repository with web base baseURL, or "" when neither
// does, as when github.repo names a different repository than the clone's.
func MatchingRemote(ctx context.Context, dir, baseURL string) string {
	for _, remote := range remoteNames {
		out, err := gitIn(ctx, dir, "remote", "get-url", remote)
		if err != nil {
			continue
		}

		if found := baseURLFromRemote(ctx, out); found != "" && strings.EqualFold(found, baseURL) {
			return remote
		}
	}

	return ""
}

// baseURLFromRemote turns a git remote URL into the repository's web base URL,
// or "" when the URL cannot be parsed.
func baseURLFromRemote(ctx context.Context, raw string) string {
	if strings.TrimSpace(raw) == "" {
		return ""
	}

	host, org, repo, isSSH, ok := parseRemoteURL(raw)
	if !ok {
		return ""
	}

	// A custom SSH host (e.g. "github-work" defined in ~/.ssh/config) is an
	// alias, not a real hostname, so it would produce a broken web URL. Resolve
	// it the way git itself does — by asking ssh — but only for SSH remotes,
	// since HTTPS remotes already carry the real host.
	if isSSH {
		host = resolveSSHHost(ctx, host)
	}

	return fmt.Sprintf("https://%s/%s/%s", host, org, repo)
}

// ParseGithubSpec turns a user-supplied repository specification into a web base
// URL. It accepts the same shapes a git remote uses plus a bare "org/repo"
// shorthand:
//
//	https://github.com/org/repo[.git]   (and http://, git://)
//	git@github.com:org/repo.git         (the scp-like SSH shorthand)
//	ssh://git@github.com/org/repo.git
//	org/repo                            (shorthand; assumed to live on github.com)
//
// It returns ok=false when the value matches none of these. Unlike
// InferRemoteBaseURL it does not resolve SSH host aliases (there is no ambient
// repository to ask about); a value that needs that should be given as a full
// URL instead.
func ParseGithubSpec(spec string) (baseURL string, ok bool) {
	spec = strings.TrimSpace(spec)
	if spec == "" {
		return "", false
	}

	// Bare "org/repo": no scheme and no host (a ":" would mean scp-like syntax).
	// We assume github.com, since the tool builds GitHub-style link paths. Unlike
	// a full URL — where extra path segments (e.g. "/tree/main") are expected and
	// trimmed — the shorthand must be *exactly* two segments: an explicit value is
	// the user naming a repo, so "org/repo/extra" is rejected rather than silently
	// reduced to "org/extra".
	if !schemePrefix.MatchString(spec) && !strings.Contains(spec, ":") {
		segments := strings.Split(strings.TrimSuffix(strings.Trim(spec, "/"), ".git"), "/")
		if len(segments) != 2 || segments[0] == "" || segments[1] == "" {
			return "", false
		}

		return fmt.Sprintf("https://github.com/%s/%s", segments[0], segments[1]), true
	}

	host, org, repo, _, found := parseRemoteURL(spec)
	if !found {
		return "", false
	}

	return fmt.Sprintf("https://%s/%s/%s", host, org, repo), true
}

// InferDefaultBranchRef returns the remote-tracking ref for the repository's
// default branch, e.g. "origin/main". That is the branch releases are cut from
// and merged back into, which makes it the natural answer to "what has already
// shipped?" when the caller does not name one.
//
// It reads the symbolic ref `git clone` records; a repository with no origin,
// or one cloned before that ref existed, yields an empty string and the caller
// then treats already-shipped detection as unavailable.
func InferDefaultBranchRef(ctx context.Context, dir string) string {
	out, err := gitIn(ctx, dir, "symbolic-ref", "--quiet", "--short", "refs/remotes/origin/HEAD")
	if err != nil {
		return ""
	}

	ref := strings.TrimSpace(out)
	if !IsValidRefName(ref) {
		return ""
	}

	return ref
}

// ErrNoRangeStart means no tag on the remote is reachable from HEAD, so the
// range has no default start and the user has to name one.
var ErrNoRangeStart = errors.New(
	"no release tag reachable from HEAD was found on the remote: pass a ref or set git.last_ref",
)

// NewestReachableTag returns the newest tag on remote whose commit is an
// ancestor of HEAD: the last release this branch already contains, and so the
// default start of the reported range. remote "" means the repository's first
// remote.
//
// It returns the tag's name for display and the object hash it points at. The
// hash is what to pass to Log, because the tag can exist on the remote without
// being fetched under that name locally.
//
// Tags are tried newest version first (`--sort=-v:refname`). A tag whose commit
// is missing locally, or that sits on a branch HEAD never merged, is skipped.
// With no remote or no reachable tag it returns ErrNoRangeStart.
func NewestReachableTag(ctx context.Context, dir, remote string) (tag, hash string, err error) {
	if remote == "" {
		remote = firstRemote(ctx, dir)
		if remote == "" {
			return "", "", ErrNoRangeStart
		}
	}

	// A remote name shaped like an option would be read by git as one.
	if !IsValidRefName(remote) {
		return "", "", fmt.Errorf("invalid git remote name %q: expected a name such as \"origin\"", remote)
	}

	output, err := gitNoPrompt(ctx, dir, "ls-remote", "--tags", "--refs", "--sort=-v:refname", remote)
	if err != nil {
		return "", "", fmt.Errorf("could not list the tags on remote %q: %w", remote, err)
	}

	// Each line is "<hash>\trefs/tags/<name>".
	for line := range strings.SplitSeq(output, "\n") {
		hash, ref, ok := strings.Cut(strings.TrimSpace(line), "\t")
		if !ok || !isValidHashFormat(hash) {
			continue
		}

		// Exit status 0 means "is an ancestor"; 1 means it is not, and 128 means
		// the object is not here. Both failures mean the same: skip the tag.
		if _, err := gitIn(ctx, dir, "merge-base", "--is-ancestor", hash, "HEAD"); err == nil {
			return strings.TrimPrefix(ref, "refs/tags/"), hash, nil
		}
	}

	return "", "", ErrNoRangeStart
}

// ResolveCommit returns the full hash of the commit ref names — a hash, HEAD~N,
// or a branch or tag name, a tag peeled to its commit — or "" when ref is
// malformed or does not resolve. The cli records the range's ends with it.
func ResolveCommit(ctx context.Context, dir, ref string) string {
	if !isValidRangeStart(ref) {
		return ""
	}

	hash, err := commitHash(ctx, dir, ref)
	if err != nil {
		return ""
	}

	return hash
}

// commitHash returns the full hash of the commit ref names, or git's error when
// it names none. The caller format-checks ref.
//
// The "^{commit}" suffix makes git look for a commit. Without it, git accepts
// the hash of a file or a tree, and any 40 hex characters, also when no such
// object exists.
func commitHash(ctx context.Context, dir, ref string) (string, error) {
	output, err := gitIn(ctx, dir, "rev-parse", "--verify", "--quiet", ref+"^{commit}")

	return strings.TrimSpace(output), err
}

// firstRemote returns the first remote `git remote` lists, or "" when there is
// none.
func firstRemote(ctx context.Context, dir string) string {
	output, err := gitIn(ctx, dir, "remote")
	if err != nil {
		return ""
	}

	name, _, _ := strings.Cut(strings.TrimSpace(output), "\n")

	return name
}

// gitIn runs `git <args...>` in dir and returns its stdout.
func gitIn(ctx context.Context, dir string, args ...string) (string, error) {
	return gitWithEnv(ctx, dir, nil, args...)
}

// gitNoPrompt runs `git <args...>` in dir like gitIn, but with terminal prompts
// turned off, so a remote that asks for credentials fails at once instead of
// waiting for input nobody will type. Every command that contacts a remote
// runs here.
//
// GIT_TERMINAL_PROMPT covers git's own prompts, for HTTPS. ssh ignores it, so
// ssh is told to ask a program that always fails. Setting GIT_SSH_COMMAND to
// use BatchMode instead would override the user's core.sshCommand.
func gitNoPrompt(ctx context.Context, dir string, args ...string) (string, error) {
	return gitWithEnv(ctx, dir, []string{
		"GIT_TERMINAL_PROMPT=0",
		"SSH_ASKPASS=false",
		"SSH_ASKPASS_REQUIRE=force",
	}, args...)
}

// gitWithEnv runs `git <args...>` in dir with extra environment variables
// (NAME=value) added to this process's own, and returns its stdout.
//
// Every git command in this package except the piped pair in runPiped runs
// here. On failure the error carries git's own stderr, so the user reads git's
// reason ("not a git repository", "could not read from remote repository")
// instead of a bare "exit status 128".
func gitWithEnv(ctx context.Context, dir string, env []string, args ...string) (string, error) {
	//nolint:gosec // G204: the program is always "git"; callers format-check every ref and remote argument.
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir

	if env != nil {
		cmd.Env = append(os.Environ(), env...)
	}

	var stdout, stderr strings.Builder

	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		stderrText := strings.TrimSpace(stderr.String())
		if stderrText != "" {
			return "", fmt.Errorf("%w: %s", err, stderrText)
		}

		return "", err
	}

	return stdout.String(), nil
}

// remoteURL returns the fetch URL of the repository's "origin" remote, falling
// back to "upstream". It returns an empty string when neither exists.
func remoteURL(ctx context.Context, dir string) string {
	for _, remote := range remoteNames {
		out, err := gitIn(ctx, dir, "remote", "get-url", remote)
		if err != nil {
			continue
		}

		if trimmed := strings.TrimSpace(out); trimmed != "" {
			return trimmed
		}
	}

	return ""
}

// parseRemoteURL pulls the host, organization, and repository name out of a git
// remote URL. It understands the three shapes git uses:
//
//	https://host/org/repo.git          (and http://, git://)
//	ssh://git@host/org/repo.git
//	git@host:org/repo.git              (the scp-like SSH shorthand)
//
// isSSH reports whether the remote uses SSH, so the caller knows whether the
// host might be a ~/.ssh/config alias that needs resolving. ok is false when the
// URL does not contain at least "org/repo".
func parseRemoteURL(raw string) (host, org, repo string, isSSH, ok bool) {
	raw = strings.TrimSpace(raw)

	var hostPart, pathPart string

	switch {
	case schemePrefix.MatchString(raw):
		parsed, err := url.Parse(raw)
		if err != nil || parsed.Hostname() == "" {
			return "", "", "", false, false
		}

		hostPart = parsed.Hostname()
		pathPart = parsed.Path
		isSSH = parsed.Scheme == "ssh"

	case strings.Contains(raw, ":"):
		// scp-like shorthand: [user@]host:path. Drop an optional "user@" prefix,
		// then split on the first colon into host and path.
		rest := raw
		if at := strings.LastIndex(rest, "@"); at >= 0 {
			rest = rest[at+1:]
		}

		var found bool

		hostPart, pathPart, found = strings.Cut(rest, ":")
		if !found {
			return "", "", "", false, false
		}

		isSSH = true

	default:
		return "", "", "", false, false
	}

	// Reject a host that is empty or not a plausible hostname/alias. This keeps a
	// crafted remote (e.g. one whose "host" is "-oProxyCommand=…") from reaching
	// `ssh -G` as a smuggled flag, and out of the constructed web URL.
	if !validHost.MatchString(hostPart) {
		return "", "", "", false, false
	}

	org, repo, ok = splitOrgRepo(pathPart)
	if !ok {
		return "", "", "", false, false
	}

	return hostPart, org, repo, isSSH, true
}

// splitOrgRepo extracts the organization (first path segment) and repository
// name (last path segment, minus a trailing ".git") from a remote URL path.
// It returns ok=false when the path has fewer than two segments.
func splitOrgRepo(path string) (org, repo string, ok bool) {
	path = strings.Trim(path, "/")
	path = strings.TrimSuffix(path, ".git")

	if path == "" {
		return "", "", false
	}

	const minPathSegments = 2 // We need at least "org/repo".

	segments := strings.Split(path, "/")
	if len(segments) < minPathSegments {
		return "", "", false
	}

	org = segments[0]
	repo = segments[len(segments)-1]

	if org == "" || repo == "" {
		return "", "", false
	}

	return org, repo, true
}

// resolveSSHHost turns a (possibly aliased) SSH host into its real hostname by
// running `ssh -G`, which prints the effective configuration — including any
// HostName from ~/.ssh/config — without making a network connection. If ssh is
// unavailable or fails, it returns the host unchanged so behavior degrades
// gracefully.
func resolveSSHHost(ctx context.Context, host string) string {
	//nolint:gosec // G204: host comes from the repo's own remote; `ssh -G` only prints config, it does not connect.
	cmd := exec.CommandContext(ctx, "ssh", "-G", host)

	out, err := cmd.Output()
	if err != nil {
		return host
	}

	// `ssh -G` prints one "key value" pair per line; we want "hostname".
	for line := range strings.SplitSeq(string(out), "\n") {
		fields := strings.Fields(line)
		if len(fields) == 2 && fields[0] == "hostname" {
			return fields[1]
		}
	}

	return host
}
