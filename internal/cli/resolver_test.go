package cli

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"testing"

	"github.com/alexander-danilenko/shipnotes/internal/domain/notes"
	"github.com/alexander-danilenko/shipnotes/internal/domain/report"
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

func note(text string) report.Notice {
	return report.Notice{Severity: report.Note, Text: text}
}

func warning(text string) report.Notice {
	return report.Notice{Severity: report.Warning, Text: text}
}

// githubLookup is the answer of the fake GitHub repository lookup, and the
// wantURL the lookup must be called with.
type githubLookup struct{ wantURL, baseURL, remote string }

// fakeLookups describes what each fake git lookup returns. A nil field means
// the lookup must not be called: the fake fails the test when it is.
type fakeLookups struct {
	github           *githubLookup
	defaultBranchRef *string
	tag, hash        string
	tagErr           error
	tagAllowed       bool
}

func (f fakeLookups) resolver(t *testing.T) resolver {
	t.Helper()

	return resolver{
		githubRepository: func(_ context.Context, wantURL string) (string, string) {
			if f.github == nil {
				t.Error("GitHub repository looked up although github.repo is set and no remote is needed")

				return "", ""
			}

			if wantURL != f.github.wantURL {
				t.Errorf("GitHub repository looked up with wantURL %q, want %q", wantURL, f.github.wantURL)
			}

			return f.github.baseURL, f.github.remote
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
		// Every ref resolves, to a value that names it, so a test can see
		// which ref was resolved.
		commitHash: func(_ context.Context, ref string) string {
			return "commit of " + ref
		},
	}
}

// The run record says which ref started and ended the range, what scanned
// for released work, and where each choice came from.
func TestResolveRun(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name          string
		lookups       fakeLookups
		gitConfig     config.Git
		positionalRef string
		want          notes.Run
	}{
		{
			name:          "the argument and git.shipped_ref",
			gitConfig:     config.Git{ShippedRef: "origin/release", Remote: "origin"},
			positionalRef: "v1.0.0",
			want: notes.Run{
				RangeStart: notes.RangeStart{Ref: "v1.0.0", Hash: "commit of v1.0.0", Source: notes.RangeStartFromArgument},
				RangeEnd:   notes.RangeEnd{Ref: "HEAD", Hash: "commit of HEAD"},
				ShippedRef: notes.ShippedRef{Ref: "origin/release", Source: notes.ShippedRefFromConfig},
				Remote:     "origin",
			},
		},
		{
			name:      "git.last_ref and the default branch",
			lookups:   fakeLookups{defaultBranchRef: new("origin/main")},
			gitConfig: config.Git{LastRef: "abc1234"},
			want: notes.Run{
				RangeStart: notes.RangeStart{Ref: "abc1234", Hash: "commit of abc1234", Source: notes.RangeStartFromLastRef},
				RangeEnd:   notes.RangeEnd{Ref: "HEAD", Hash: "commit of HEAD"},
				ShippedRef: notes.ShippedRef{Ref: "origin/main", Source: notes.ShippedRefFromDefaultBranch},
			},
		},
		{
			// The tag may not exist locally under its name, so its object hash
			// is what gets peeled to the commit.
			name:      "the newest tag and no shipped ref",
			lookups:   fakeLookups{defaultBranchRef: new(""), tag: "v1.2.3", hash: "deadbeef", tagAllowed: true},
			gitConfig: config.Git{Remote: "origin"},
			want: notes.Run{
				RangeStart: notes.RangeStart{Ref: "v1.2.3", Hash: "commit of deadbeef", Source: notes.RangeStartFromNewestTag},
				RangeEnd:   notes.RangeEnd{Ref: "HEAD", Hash: "commit of HEAD"},
				ShippedRef: notes.ShippedRef{Source: notes.ShippedRefNone},
				Remote:     "origin",
			},
		},
		{
			// Only a remote name reaches the output: a URL typed here could
			// carry a password.
			name:          "a remote that is not a name is left out",
			gitConfig:     config.Git{ShippedRef: "origin/main", Remote: "https://me:secret@example.com/repo.git"},
			positionalRef: "v1.0.0",
			want: notes.Run{
				RangeStart: notes.RangeStart{Ref: "v1.0.0", Hash: "commit of v1.0.0", Source: notes.RangeStartFromArgument},
				RangeEnd:   notes.RangeEnd{Ref: "HEAD", Hash: "commit of HEAD"},
				ShippedRef: notes.ShippedRef{Ref: "origin/main", Source: notes.ShippedRefFromConfig},
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			got, err := test.lookups.resolver(t).resolve(
				t.Context(), config.Github{Repo: "acme/widgets"}, test.gitConfig, test.positionalRef, false)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if !reflect.DeepEqual(got.run, test.want) {
				t.Errorf("run = %+v, want %+v", got.run, test.want)
			}
		})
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
				notices:       []report.Notice{note("Reading already-released work from origin/release.")},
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
			lookups:       fakeLookups{github: &githubLookup{baseURL: "https://github.com/acme/inferred", remote: "upstream"}},
			gitConfig:     config.Git{ShippedRef: "origin/main"},
			positionalRef: "v1.0.0",
			want: repositoryContext{
				githubBaseURL: "https://github.com/acme/inferred",
				githubRemote:  "upstream",
				shippedRef:    "origin/main",
				rangeStart:    "v1.0.0",
				notices:       []report.Notice{note("Reading already-released work from origin/main.")},
			},
		},
		{
			name:          "no github repository warns",
			lookups:       fakeLookups{github: &githubLookup{}},
			gitConfig:     config.Git{ShippedRef: "origin/main"},
			positionalRef: "v1.0.0",
			want: repositoryContext{
				shippedRef: "origin/main",
				rangeStart: "v1.0.0",
				notices: []report.Notice{
					warning(noRepositoryWarning),
					note("Reading already-released work from origin/main."),
				},
			},
		},
		{
			name:          "repository not on github.com warns",
			lookups:       fakeLookups{github: &githubLookup{baseURL: "https://gitlab.com/acme/widgets", remote: "origin"}},
			gitConfig:     config.Git{ShippedRef: "origin/main"},
			positionalRef: "v1.0.0",
			want: repositoryContext{
				githubBaseURL: "https://gitlab.com/acme/widgets",
				githubRemote:  "origin",
				shippedRef:    "origin/main",
				rangeStart:    "v1.0.0",
				notices: []report.Notice{
					warning("https://gitlab.com/acme/widgets is not on github.com; commit and " +
						"pull-request links use GitHub's URL format and may not resolve for this host."),
					note("Reading already-released work from origin/main."),
				},
			},
		},
		{
			name:          "required github repository missing is fatal",
			lookups:       fakeLookups{github: &githubLookup{}},
			requireGitHub: true,
			wantErr: "the github_markdown_links preprocessor needs a GitHub repository, " +
				"but none was found via github.repo or the git remote",
		},
		{
			name:          "required github repository not on github.com is fatal without a warning",
			lookups:       fakeLookups{github: &githubLookup{baseURL: "https://gitlab.com/acme/widgets", remote: "origin"}},
			requireGitHub: true,
			wantErr: "the github_markdown_links preprocessor needs a repository on github.com, " +
				"but https://gitlab.com/acme/widgets is not",
		},
		{
			// The links keep the spelling of github.repo, not the remote's.
			name: "required github repository on github.com passes, with its remote",
			lookups: fakeLookups{github: &githubLookup{
				wantURL: "https://github.com/acme/widgets", baseURL: "https://github.com/Acme/widgets", remote: "upstream",
			}},
			github:        config.Github{Repo: "acme/widgets"},
			gitConfig:     config.Git{ShippedRef: "origin/main"},
			positionalRef: "v1.0.0",
			requireGitHub: true,
			want: repositoryContext{
				githubBaseURL: "https://github.com/acme/widgets",
				githubRemote:  "upstream",
				shippedRef:    "origin/main",
				rangeStart:    "v1.0.0",
				notices:       []report.Notice{note("Reading already-released work from origin/main.")},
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
			lookups:       fakeLookups{github: &githubLookup{}},
			gitConfig:     config.Git{ShippedRef: "-bad-ref"},
			positionalRef: "v1.0.0",
			want:          repositoryContext{notices: []report.Notice{warning(noRepositoryWarning)}},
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
				notices:       []report.Notice{note(inferredShippedRefNote)},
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
				notices:       []report.Notice{warning(noReleaseBranchWarning)},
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
				notices:       []report.Notice{note("Reading already-released work from origin/main.")},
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
				notices:       []report.Notice{note("Reading already-released work from origin/main.")},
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
				notices: []report.Notice{
					note("Reading already-released work from origin/main."),
					note("Starting after the last release tag, v1.2.3."),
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
				if got.githubBaseURL != test.want.githubBaseURL || got.githubRemote != test.want.githubRemote ||
					got.shippedRef != test.want.shippedRef || got.rangeStart != test.want.rangeStart {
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

	want := []report.Notice{warning(noReleaseBranchWarning)}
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
