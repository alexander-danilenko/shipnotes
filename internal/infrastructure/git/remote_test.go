package git

import (
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"
)

// A remote that wants credentials must fail the lookup, not wait for input.
func TestNewestReachableTagNeverPrompts(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed; skipping integration test")
	}

	// Keep the developer's credential helpers and askpass programs out.
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_ASKPASS", "")
	t.Setenv("GIT_TERMINAL_PROMPT", "1")

	// Stands in for ssh: prints the two variables that control ssh's prompts.
	t.Setenv("GIT_SSH_COMMAND", `echo "askpass=$SSH_ASKPASS require=$SSH_ASKPASS_REQUIRE" >&2; exit 1;`)
	t.Setenv("GIT_SSH_VARIANT", "ssh")

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("WWW-Authenticate", `Basic realm="test"`)
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer server.Close()

	cases := []struct{ name, url, want string }{
		{"https", server.URL + "/acme/widgets.git", "terminal prompts disabled"},
		{"ssh", "ssh://git@example.invalid/acme/widgets.git", "askpass=false require=force"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			runGit(t, dir, "init")
			runGit(t, dir, "remote", "add", "origin", tc.url)

			_, _, err := NewestReachableTag(t.Context(), dir, "")
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("got %v, want an error containing %q", err, tc.want)
			}
		})
	}
}

func TestParseRemoteURL(t *testing.T) {
	cases := []struct {
		name   string
		raw    string
		host   string
		org    string
		repo   string
		isSSH  bool
		wantOK bool
	}{
		{
			name: "https with .git suffix",
			raw:  "https://github.com/acme/widgets.git",
			host: "github.com", org: "acme", repo: "widgets", isSSH: false, wantOK: true,
		},
		{
			name: "https without .git suffix",
			raw:  "https://github.com/acme/widgets",
			host: "github.com", org: "acme", repo: "widgets", isSSH: false, wantOK: true,
		},
		{
			name: "https with embedded user",
			raw:  "https://user@github.com/acme/widgets.git",
			host: "github.com", org: "acme", repo: "widgets", isSSH: false, wantOK: true,
		},
		{
			name: "scp-like ssh shorthand",
			raw:  "git@github.com:acme/widgets.git",
			host: "github.com", org: "acme", repo: "widgets", isSSH: true, wantOK: true,
		},
		{
			name: "ssh url",
			raw:  "ssh://git@github.com/acme/widgets.git",
			host: "github.com", org: "acme", repo: "widgets", isSSH: true, wantOK: true,
		},
		{
			name: "ssh url with port",
			raw:  "ssh://git@github.com:22/acme/widgets.git",
			host: "github.com", org: "acme", repo: "widgets", isSSH: true, wantOK: true,
		},
		{
			name: "custom ssh host alias",
			raw:  "git@github-work:acme/widgets.git",
			host: "github-work", org: "acme", repo: "widgets", isSSH: true, wantOK: true,
		},
		{
			name: "git protocol",
			raw:  "git://github.com/acme/widgets.git",
			host: "github.com", org: "acme", repo: "widgets", isSSH: false, wantOK: true,
		},
		{
			name: "nested groups keep first and last segment",
			raw:  "git@gitlab.com:group/sub/widgets.git",
			host: "gitlab.com", org: "group", repo: "widgets", isSSH: true, wantOK: true,
		},
		{
			name:   "missing repo segment",
			raw:    "https://github.com/acme",
			wantOK: false,
		},
		{
			name:   "not a url",
			raw:    "not a remote",
			wantOK: false,
		},
		{
			name:   "host smuggling an ssh flag is rejected",
			raw:    "git@-oProxyCommand=evil:acme/widgets.git",
			wantOK: false,
		},
		{
			name:   "empty",
			raw:    "",
			wantOK: false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			host, org, repo, isSSH, ok := parseRemoteURL(tc.raw)

			if ok != tc.wantOK {
				t.Fatalf("ok = %v, want %v", ok, tc.wantOK)
			}

			if !tc.wantOK {
				return
			}

			if host != tc.host || org != tc.org || repo != tc.repo || isSSH != tc.isSSH {
				t.Errorf("got host=%q org=%q repo=%q ssh=%v; want host=%q org=%q repo=%q ssh=%v",
					host, org, repo, isSSH, tc.host, tc.org, tc.repo, tc.isSSH)
			}
		})
	}
}

func TestParseGithubSpec(t *testing.T) {
	cases := []struct {
		name    string
		spec    string
		baseURL string
		wantOK  bool
	}{
		{name: "bare org/repo assumes github.com", spec: "acme/widgets", baseURL: "https://github.com/acme/widgets", wantOK: true},
		{name: "bare with surrounding spaces", spec: "  acme/widgets  ", baseURL: "https://github.com/acme/widgets", wantOK: true},
		{name: "https url", spec: "https://github.com/acme/widgets", baseURL: "https://github.com/acme/widgets", wantOK: true},
		{name: "https url with .git", spec: "https://github.com/acme/widgets.git", baseURL: "https://github.com/acme/widgets", wantOK: true},
		{name: "scp-like ssh shorthand", spec: "git@github.com:acme/widgets.git", baseURL: "https://github.com/acme/widgets", wantOK: true},
		{name: "ssh url", spec: "ssh://git@github.com/acme/widgets.git", baseURL: "https://github.com/acme/widgets", wantOK: true},
		{name: "non-github host is parsed (caller warns)", spec: "https://gitlab.com/group/widgets", baseURL: "https://gitlab.com/group/widgets", wantOK: true},
		{name: "bare single segment is rejected", spec: "widgets", wantOK: false},
		{name: "bare three segments is rejected", spec: "acme/widgets/extra", wantOK: false},
		{name: "garbage is rejected", spec: "not a repo", wantOK: false},
		{name: "empty is rejected", spec: "", wantOK: false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			baseURL, ok := ParseGithubSpec(tc.spec)

			if ok != tc.wantOK {
				t.Fatalf("ok = %v, want %v", ok, tc.wantOK)
			}

			if tc.wantOK && baseURL != tc.baseURL {
				t.Errorf("baseURL = %q, want %q", baseURL, tc.baseURL)
			}
		})
	}
}

func TestFindGithubRepository(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed; skipping integration test")
	}

	const (
		fork     = "https://github.com/me/widgets"
		original = "https://github.com/Acme/widgets"
	)

	tests := []struct {
		name             string
		origin, upstream string // the remote's URL, or "" for no such remote
		wantURL          string
		baseURL, remote  string
	}{
		{name: "origin only", origin: fork + ".git", baseURL: fork, remote: "origin"},
		{name: "upstream only", upstream: original + ".git", baseURL: original, remote: "upstream"},
		{name: "both", origin: fork, upstream: original, baseURL: fork, remote: "origin"},
		{name: "origin cannot be parsed", origin: "/srv/mirror", upstream: original, baseURL: original, remote: "upstream"},
		{name: "neither can be parsed", origin: "/srv/mirror", upstream: "/srv/other"},
		{name: "no remote"},
		{name: "github.repo matches origin", origin: fork, upstream: original, wantURL: fork, baseURL: fork, remote: "origin"},
		{
			name: "github.repo matches upstream in another case", origin: fork, upstream: original,
			wantURL: "https://github.com/acme/widgets", baseURL: original, remote: "upstream",
		},
		{
			name: "github.repo matches no remote", origin: fork, upstream: original,
			wantURL: "https://github.com/acme/other",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			dir := t.TempDir()
			runGit(t, dir, "init")

			if test.origin != "" {
				runGit(t, dir, "remote", "add", "origin", test.origin)
			}

			if test.upstream != "" {
				runGit(t, dir, "remote", "add", "upstream", test.upstream)
			}

			baseURL, remote := FindGithubRepository(t.Context(), dir, test.wantURL)
			if baseURL != test.baseURL || remote != test.remote {
				t.Errorf("got (%q, %q), want (%q, %q)", baseURL, remote, test.baseURL, test.remote)
			}
		})
	}
}

// TestGitInKeepsStderr checks that a failing git command reports git's own
// reason, not only its exit status.
func TestGitInKeepsStderr(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed; skipping integration test")
	}

	// GIT_CEILING_DIRECTORIES stops git from finding a repository above the
	// temporary directory, so the directory is surely not inside one.
	dir := t.TempDir()
	t.Setenv("GIT_CEILING_DIRECTORIES", dir)

	_, err := gitIn(t.Context(), dir, "rev-parse", "--git-dir")
	if err == nil {
		t.Fatal("gitIn in a non-repository directory returned no error")
	}

	if !strings.Contains(err.Error(), "not a git repository") {
		t.Errorf("gitIn error = %q, want it to contain git's stderr %q", err, "not a git repository")
	}
}

// TestResolveCommit checks that a tag, by name or by the object hash the
// remote lists, resolves to its commit, and that a bad ref resolves to "".
func TestResolveCommit(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not installed; skipping integration test")
	}

	dir := setUpTaggedRemote(t)
	commit := gitOutput(t, dir, "rev-parse", "v1.1.0^{commit}")
	tagObject := gitOutput(t, dir, "rev-parse", "v1.1.0")

	if tagObject == commit {
		t.Fatal("v1.1.0 should be an annotated tag, whose object is not its commit")
	}

	for ref, want := range map[string]string{
		"v1.1.0":       commit,
		tagObject:      commit,
		"HEAD":         gitOutput(t, dir, "rev-parse", "HEAD"),
		"no-such-tag":  "",
		"--output=foo": "",
	} {
		if got := ResolveCommit(t.Context(), dir, ref); got != want {
			t.Errorf("ResolveCommit(%q) = %q, want %q", ref, got, want)
		}
	}
}
