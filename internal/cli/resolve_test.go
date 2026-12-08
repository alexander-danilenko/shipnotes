package cli

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/alexander-danilenko/shipnotes/internal/infrastructure/config"
	"github.com/alexander-danilenko/shipnotes/internal/infrastructure/git"
)

const (
	noRepositoryWarning = "No GitHub repository found via github.repo or the git remote; " +
		"commit and pull-request links will be omitted."
	noReleaseBranchWarning = "No release branch found via git.shipped_ref or the git remote; " +
		"already-shipped detection is off."
	inferredShippedRefNote = "Reading already-released work from origin/main " +
		"(the repository's default branch; set git.shipped_ref to change it)."
)

// fakeLookups describes what each fake git lookup returns. A nil field means
// the lookup must not be called: the fake fails the test when it is.
type fakeLookups struct {
	remoteBaseURL    *string
	defaultBranchRef *string
	tag, hash        string
	tagErr           error
	tagAllowed       bool
}

func (f fakeLookups) resolver(t *testing.T) resolver {
	t.Helper()

	return resolver{
		remoteBaseURL: func(context.Context) string {
			if f.remoteBaseURL == nil {
				t.Error("remote base URL looked up although github.repo is set")

				return ""
			}

			return *f.remoteBaseURL
		},
		defaultBranchRef: func(context.Context) string {
			if f.defaultBranchRef == nil {
				t.Error("default branch looked up although git.shipped_ref is set")

				return ""
			}

			return *f.defaultBranchRef
		},
		newestReachableTag: func(_ context.Context, remote string) (string, string, error) {
			if !f.tagAllowed {
				t.Error("newest tag looked up although a range start is given")
			}

			if remote != "origin" {
				t.Errorf("newest tag looked up on remote %q, want origin", remote)
			}

			return f.tag, f.hash, f.tagErr
		},
	}
}

func TestResolve(t *testing.T) {
	t.Parallel()

	// Every case below sets the values it does not test so that their
	// lookups are not needed: an explicit github.repo, git.shipped_ref and
	// positional ref, unless the case is about that value.
	tests := []struct {
		name          string
		lookups       fakeLookups
		github        config.Github
		gitConfig     config.Git
		positionalRef string
		requireGitHub bool
		want          repositoryContext
		wantErr       string
	}{
		{
			name:          "explicit values need no lookup",
			github:        config.Github{Repo: "acme/widgets"},
			gitConfig:     config.Git{ShippedRef: "origin/release"},
			positionalRef: "v1.0.0",
			want: repositoryContext{
				githubBaseURL: "https://github.com/acme/widgets",
				shippedRef:    "origin/release",
				rangeStart:    "v1.0.0",
				notices:       []notice{{noticeNote, "Reading already-released work from origin/release."}},
			},
		},
		{
			name:          "unparseable github.repo is fatal",
			github:        config.Github{Repo: "not a repo"},
			gitConfig:     config.Git{ShippedRef: "origin/main"},
			positionalRef: "v1.0.0",
			wantErr:       `could not parse github.repo "not a repo": expected a URL, an SSH remote, or "org/repo"`,
		},
		{
			name:          "github repository inferred from the remote",
			lookups:       fakeLookups{remoteBaseURL: new("https://github.com/acme/inferred")},
			gitConfig:     config.Git{ShippedRef: "origin/main"},
			positionalRef: "v1.0.0",
			want: repositoryContext{
				githubBaseURL: "https://github.com/acme/inferred",
				shippedRef:    "origin/main",
				rangeStart:    "v1.0.0",
				notices:       []notice{{noticeNote, "Reading already-released work from origin/main."}},
			},
		},
		{
			name:          "no github repository warns",
			lookups:       fakeLookups{remoteBaseURL: new("")},
			gitConfig:     config.Git{ShippedRef: "origin/main"},
			positionalRef: "v1.0.0",
			want: repositoryContext{
				shippedRef: "origin/main",
				rangeStart: "v1.0.0",
				notices: []notice{
					{noticeWarning, noRepositoryWarning},
					{noticeNote, "Reading already-released work from origin/main."},
				},
			},
		},
		{
			name:          "repository not on github.com warns",
			lookups:       fakeLookups{remoteBaseURL: new("https://gitlab.com/acme/widgets")},
			gitConfig:     config.Git{ShippedRef: "origin/main"},
			positionalRef: "v1.0.0",
			want: repositoryContext{
				githubBaseURL: "https://gitlab.com/acme/widgets",
				shippedRef:    "origin/main",
				rangeStart:    "v1.0.0",
				notices: []notice{
					{noticeWarning, "https://gitlab.com/acme/widgets is not on github.com; commit and " +
						"pull-request links use GitHub's URL format and may not resolve for this host."},
					{noticeNote, "Reading already-released work from origin/main."},
				},
			},
		},
		{
			name:          "required github repository missing is fatal",
			lookups:       fakeLookups{remoteBaseURL: new("")},
			requireGitHub: true,
			wantErr: "the github_markdown_links preprocessor needs a GitHub repository, " +
				"but none was found via github.repo or the git remote",
		},
		{
			name:          "required github repository not on github.com is fatal without a warning",
			lookups:       fakeLookups{remoteBaseURL: new("https://gitlab.com/acme/widgets")},
			requireGitHub: true,
			wantErr: "the github_markdown_links preprocessor needs a repository on github.com, " +
				"but https://gitlab.com/acme/widgets is not",
		},
		{
			name:          "required github repository on github.com passes",
			github:        config.Github{Repo: "acme/widgets"},
			gitConfig:     config.Git{ShippedRef: "origin/main"},
			positionalRef: "v1.0.0",
			requireGitHub: true,
			want: repositoryContext{
				githubBaseURL: "https://github.com/acme/widgets",
				shippedRef:    "origin/main",
				rangeStart:    "v1.0.0",
				notices:       []notice{{noticeNote, "Reading already-released work from origin/main."}},
			},
		},
		{
			name:          "invalid git.shipped_ref is fatal",
			github:        config.Github{Repo: "acme/widgets"},
			gitConfig:     config.Git{ShippedRef: "-bad-ref"},
			positionalRef: "v1.0.0",
			wantErr: `could not use git.shipped_ref "-bad-ref": ` +
				`expected a branch or tag name such as "origin/main"`,
		},
		{
			name:          "a warning before a fatal error is kept",
			lookups:       fakeLookups{remoteBaseURL: new("")},
			gitConfig:     config.Git{ShippedRef: "-bad-ref"},
			positionalRef: "v1.0.0",
			want:          repositoryContext{notices: []notice{{noticeWarning, noRepositoryWarning}}},
			wantErr: `could not use git.shipped_ref "-bad-ref": ` +
				`expected a branch or tag name such as "origin/main"`,
		},
		{
			name:          "shipped ref inferred from the default branch",
			lookups:       fakeLookups{defaultBranchRef: new("origin/main")},
			github:        config.Github{Repo: "acme/widgets"},
			positionalRef: "v1.0.0",
			want: repositoryContext{
				githubBaseURL: "https://github.com/acme/widgets",
				shippedRef:    "origin/main",
				rangeStart:    "v1.0.0",
				notices:       []notice{{noticeNote, inferredShippedRefNote}},
			},
		},
		{
			name:          "no shipped ref warns",
			lookups:       fakeLookups{defaultBranchRef: new("")},
			github:        config.Github{Repo: "acme/widgets"},
			positionalRef: "v1.0.0",
			want: repositoryContext{
				githubBaseURL: "https://github.com/acme/widgets",
				rangeStart:    "v1.0.0",
				notices:       []notice{{noticeWarning, noReleaseBranchWarning}},
			},
		},
		{
			name:      "git.last_ref starts the range when no ref is given",
			github:    config.Github{Repo: "acme/widgets"},
			gitConfig: config.Git{ShippedRef: "origin/main", LastRef: "abc123"},
			want: repositoryContext{
				githubBaseURL: "https://github.com/acme/widgets",
				shippedRef:    "origin/main",
				rangeStart:    "abc123",
				notices:       []notice{{noticeNote, "Reading already-released work from origin/main."}},
			},
		},
		{
			name:      "the positional ref wins over git.last_ref",
			github:    config.Github{Repo: "acme/widgets"},
			gitConfig: config.Git{ShippedRef: "origin/main", LastRef: "abc123"},

			positionalRef: "v1.0.0",
			want: repositoryContext{
				githubBaseURL: "https://github.com/acme/widgets",
				shippedRef:    "origin/main",
				rangeStart:    "v1.0.0",
				notices:       []notice{{noticeNote, "Reading already-released work from origin/main."}},
			},
		},
		{
			name:      "range start inferred from the newest tag",
			lookups:   fakeLookups{tag: "v1.2.3", hash: "deadbeef", tagAllowed: true},
			github:    config.Github{Repo: "acme/widgets"},
			gitConfig: config.Git{ShippedRef: "origin/main", Remote: "origin"},
			want: repositoryContext{
				githubBaseURL: "https://github.com/acme/widgets",
				shippedRef:    "origin/main",
				rangeStart:    "deadbeef",
				notices: []notice{
					{noticeNote, "Reading already-released work from origin/main."},
					{noticeNote, "Starting after the last release tag, v1.2.3."},
				},
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			got, err := test.lookups.resolver(t).resolve(
				t.Context(), test.github, test.gitConfig, test.positionalRef, test.requireGitHub)

			if test.wantErr != "" {
				if err == nil || err.Error() != test.wantErr {
					t.Fatalf("error = %v, want %q", err, test.wantErr)
				}
			} else if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			// With an error the caller ignores the values, so only the
			// notices are compared.
			if test.wantErr == "" {
				if got.githubBaseURL != test.want.githubBaseURL || got.shippedRef != test.want.shippedRef ||
					got.rangeStart != test.want.rangeStart {
					t.Errorf("got %+v, want %+v", got, test.want)
				}
			}

			if !slices.Equal(got.notices, test.want.notices) {
				t.Errorf("notices = %+v, want %+v", got.notices, test.want.notices)
			}
		})
	}
}

// A failed tag lookup is returned as it is, so the cli can recognise
// git.ErrNoRangeStart, and the notices collected before it are kept.
func TestResolveTagErrorPassesThrough(t *testing.T) {
	t.Parallel()

	lookups := fakeLookups{defaultBranchRef: new(""), tagErr: git.ErrNoRangeStart, tagAllowed: true}

	got, err := lookups.resolver(t).resolve(
		t.Context(), config.Github{Repo: "acme/widgets"}, config.Git{Remote: "origin"}, "", false)

	if !errors.Is(err, git.ErrNoRangeStart) {
		t.Fatalf("error = %v, want git.ErrNoRangeStart", err)
	}

	want := []notice{{noticeWarning, noReleaseBranchWarning}}
	if !slices.Equal(got.notices, want) {
		t.Errorf("notices = %+v, want %+v", got.notices, want)
	}
}

// The base URLs the resolver builds always parse; an unparseable one counts as
// not on github.com, so it would warn rather than pass silently.
func TestOnGitHub(t *testing.T) {
	t.Parallel()

	tests := map[string]bool{
		"https://github.com/acme/widgets": true,
		"https://gitlab.com/acme/widgets": false,
		"https://github.com:%zz/acme":     false,
	}

	for baseURL, want := range tests {
		if got := onGitHub(baseURL); got != want {
			t.Errorf("onGitHub(%q) = %v, want %v", baseURL, got, want)
		}
	}
}
