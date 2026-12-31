package cli

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/alexander-danilenko/shipnotes/internal/domain/notes"
	"github.com/alexander-danilenko/shipnotes/internal/domain/report"
	"github.com/alexander-danilenko/shipnotes/internal/infrastructure/terminal"
)

// testConfig groups conventional commits into three groups, with Jira off.
const testConfig = `groups:
  - name: Features
  - name: Fixes
  - name: Chore
routing:
  - subject: /^feat/i
    actions: [{add_group: Features}]
  - subject: /^fix/i
    actions: [{add_group: Fixes}]
  - subject: /^chore/i
    actions: [{add_group: Chore}]
`

// isolateEnv keeps the developer's own shipnotes and git settings out of a
// test: it clears every SHIPNOTES_* variable and points git at an empty
// global config with a fixed identity.
func isolateEnv(t *testing.T) {
	t.Helper()

	for _, entry := range os.Environ() {
		if name, _, _ := strings.Cut(entry, "="); strings.HasPrefix(name, "SHIPNOTES_") {
			t.Setenv(name, "")
			_ = os.Unsetenv(name)
		}
	}

	t.Setenv("GIT_CONFIG_GLOBAL", filepath.Join(t.TempDir(), "gitconfig"))
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_AUTHOR_NAME", "Test")
	t.Setenv("GIT_AUTHOR_EMAIL", "test@example.com")
	t.Setenv("GIT_COMMITTER_NAME", "Test")
	t.Setenv("GIT_COMMITTER_EMAIL", "test@example.com")
}

// gitRun runs git in dir and fails the test on error.
func gitRun(t *testing.T, dir string, args ...string) {
	t.Helper()

	cmd := exec.CommandContext(t.Context(), "git", args...)
	cmd.Dir = dir

	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

// releaseRepo builds a repository with a local bare remote: a tagged, pushed
// release, then the commits `feat: a`, `fix: b` and `chore: c`. It returns the
// repository directory. env_files defaults to the repo's own .env, which does
// not exist there, so the developer's own .env is never read.
func releaseRepo(t *testing.T) (repoDir string) {
	t.Helper()
	isolateEnv(t)

	root := t.TempDir()
	remote := filepath.Join(root, "remote.git")
	repoDir = filepath.Join(root, "repo")

	gitRun(t, root, "init", "--quiet", "--bare", remote)
	gitRun(t, root, "init", "--quiet", "--initial-branch=main", repoDir)
	gitRun(t, repoDir, "remote", "add", "origin", remote)
	gitRun(t, repoDir, "commit", "--quiet", "--allow-empty", "-m", "initial")
	gitRun(t, repoDir, "tag", "v1.0.0")
	gitRun(t, repoDir, "push", "--quiet", "origin", "main", "v1.0.0")

	for _, subject := range []string{"feat: a", "fix: b", "chore: c"} {
		gitRun(t, repoDir, "commit", "--quiet", "--allow-empty", "-m", subject)
	}

	if err := os.WriteFile(filepath.Join(repoDir, ".shipnotes.yml"), []byte(testConfig), 0o600); err != nil {
		t.Fatal(err)
	}

	return repoDir
}

// jsonNotes is the part of the --format=json output these tests check.
type jsonNotes struct {
	Commits map[string]struct {
		Topic string `json:"topic"`
		URL   string `json:"url"`
	} `json:"commits"`
	Schema string `json:"$schema"`
	Groups map[string]struct {
		Commits []string `json:"commits"`
	} `json:"groups"`
	GroupsOrder []string `json:"groups_order"`
}

// runJSON runs shipnotes with the default format on repoDir and decodes
// SHIPNOTES.json, checking it names its schema.
func runJSON(t *testing.T, repoDir string, extra ...string) jsonNotes {
	t.Helper()

	args := append([]string{"--repo-dir", repoDir, "--format=json"}, extra...)
	if code := Run(args, "test", io.Discard, io.Discard); code != 0 {
		t.Fatalf("exit code = %d, want 0", code)
	}

	raw, err := os.ReadFile(filepath.Join(repoDir, "SHIPNOTES.json"))
	if err != nil {
		t.Fatal(err)
	}

	var notes jsonNotes
	if err := json.Unmarshal(raw, &notes); err != nil {
		t.Fatalf("SHIPNOTES.json is not valid JSON: %v", err)
	}

	if want := outputSchemaURL("test"); notes.Schema != want {
		t.Errorf("$schema = %q, want %q", notes.Schema, want)
	}

	return notes
}

// topics returns the commit topics in the notes, sorted.
func (n jsonNotes) topics() []string {
	topics := make([]string, 0, len(n.Commits))
	for _, c := range n.Commits {
		topics = append(topics, c.Topic)
	}

	slices.Sort(topics)

	return topics
}

// With no ref, the range starts after the newest pushed tag, and each commit
// lands in its group, in config order.
func TestRunEndToEndJSON(t *testing.T) {
	repoDir := releaseRepo(t)

	notes := runJSON(t, repoDir)

	if want := []string{"Features", "Fixes", "Chore"}; !slices.Equal(notes.GroupsOrder, want) {
		t.Errorf("groups_order = %v, want %v", notes.GroupsOrder, want)
	}

	if want := []string{"chore: c", "feat: a", "fix: b"}; !slices.Equal(notes.topics(), want) {
		t.Errorf("commits = %v, want %v (the tagged commit must be outside the range)", notes.topics(), want)
	}

	for _, group := range []string{"Features", "Fixes", "Chore"} {
		if len(notes.Groups[group].Commits) != 1 {
			t.Errorf("group %q has %d commits, want 1", group, len(notes.Groups[group].Commits))
		}
	}
}

// An origin whose URL cannot be parsed, here a local path, leaves the links to
// upstream.
func TestRunEndToEndLinksToUpstream(t *testing.T) {
	repoDir := releaseRepo(t)
	gitRun(t, repoDir, "remote", "add", "upstream", "https://github.com/acme/widgets.git")

	notes := runJSON(t, repoDir)

	if len(notes.Commits) == 0 {
		t.Fatal("the notes have no commits")
	}

	for hash, commit := range notes.Commits {
		if want := "https://github.com/acme/widgets/commit/" + hash; commit.URL != want {
			t.Errorf("url of %q = %q, want %q", commit.Topic, commit.URL, want)
		}
	}
}

// A prepended flag rule runs first and drops the chore commit.
func TestRunEndToEndPrependedRuleSkips(t *testing.T) {
	repoDir := releaseRepo(t)

	notes := runJSON(t, repoDir,
		`--routing^=[{"subject":"/^chore/i","actions":["skip","break"]}]`)

	if want := []string{"feat: a", "fix: b"}; !slices.Equal(notes.topics(), want) {
		t.Errorf("commits = %v, want %v", notes.topics(), want)
	}
}

// A fail action, or a fail_on check that finds anything, still writes the
// notes, prints each failure and exits with code 2; with fail_on emptied for
// the run and no fail action, the same range exits 0.
func TestRunGateFailureExitsTwoAfterWritingTheNotes(t *testing.T) {
	repoDir := releaseRepo(t)
	notesPath := filepath.Join(repoDir, "SHIPNOTES.md")

	var stderr strings.Builder

	code := Run([]string{
		"--repo-dir", repoDir,
		`--routing=[{"subject":"/^fix/i","actions":[{"fail":"fixes need a ticket"},{"add_group":"Fixes"}]}]`,
		`--fail_on=["ungrouped"]`,
	}, "test", io.Discard, &stderr)
	if code != exitGateFailed {
		t.Fatalf("exit code = %d, want %d; stderr:\n%s", code, exitGateFailed, stderr.String())
	}

	if _, err := os.Stat(notesPath); err != nil {
		t.Errorf("the notes were not written: %v", err)
	}

	for _, want := range []string{"Release gate failed (3)", "fixes need a ticket: ", "fix: b", "commit is in no group: "} {
		if !strings.Contains(stderr.String(), want) {
			t.Errorf("stderr misses %q:\n%s", want, stderr.String())
		}
	}

	if code := Run([]string{"--repo-dir", repoDir, "--fail_on=[]"}, "test", io.Discard, io.Discard); code != exitOK {
		t.Errorf("exit code with the gate off = %d, want %d", code, exitOK)
	}
}

// The positional ref wins over the default range start, and with no --format
// the notes are Markdown from the built-in template, in SHIPNOTES.md.
func TestRunEndToEndRefAndMarkdown(t *testing.T) {
	repoDir := releaseRepo(t)

	if code := Run([]string{"HEAD~1", "--repo-dir", repoDir}, "test", io.Discard, io.Discard); code != 0 {
		t.Fatalf("exit code = %d, want 0", code)
	}

	raw, err := os.ReadFile(filepath.Join(repoDir, "SHIPNOTES.md"))
	if err != nil {
		t.Fatal(err)
	}

	if got := string(raw); !strings.Contains(got, "chore: c") || strings.Contains(got, "fix: b") {
		t.Errorf("SHIPNOTES.md should hold only the last commit:\n%s", got)
	}
}

// markdown.template shapes the Markdown, and --format=json ignores it.
func TestRunEndToEndMarkdownTemplate(t *testing.T) {
	repoDir := releaseRepo(t)
	template := "--markdown.template={% for commit_hash in commits_order %}{{ commits[commit_hash].topic }};{% endfor %}"

	if code := Run([]string{"--repo-dir", repoDir, template}, "test", io.Discard, io.Discard); code != 0 {
		t.Fatalf("exit code = %d, want 0", code)
	}

	raw, err := os.ReadFile(filepath.Join(repoDir, "SHIPNOTES.md"))
	if err != nil {
		t.Fatal(err)
	}

	if got, want := string(raw), "feat: a;fix: b;chore: c;"; got != want {
		t.Errorf("SHIPNOTES.md = %q, want %q", got, want)
	}

	notes := runJSON(t, repoDir, template)
	if notes.Schema == "" {
		t.Error("--format=json with a markdown.template should still write the JSON document")
	}
}

// A flag on a path that is not a config key fails validation and writes nothing.
func TestRunRejectsUnknownConfigFlag(t *testing.T) {
	repoDir := releaseRepo(t)

	if code := Run([]string{"--repo-dir", repoDir, "--jira.nope=1"}, "test", io.Discard, io.Discard); code == 0 {
		t.Fatal("exit code = 0, want a failure")
	}

	if _, err := os.Stat(filepath.Join(repoDir, "SHIPNOTES.md")); err == nil {
		t.Error("notes were written despite the invalid flag")
	}
}

// With no config file the run uses the default config: it succeeds, says so
// and points at `shipnotes init`, and lists every commit flat, with no group.
func TestRunWithoutConfigUsesTheDefault(t *testing.T) {
	repoDir := releaseRepo(t)
	if err := os.Remove(filepath.Join(repoDir, ".shipnotes.yml")); err != nil {
		t.Fatal(err)
	}

	var stderr bytes.Buffer
	if code := Run([]string{"--repo-dir", repoDir}, "test", io.Discard, &stderr); code != 0 {
		t.Fatalf("exit code = %d, want 0\n%s", code, stderr.String())
	}

	if want := "No .shipnotes.yml found; using an empty config. Run 'shipnotes init <template>' to group commits."; !strings.Contains(stderr.String(), want) {
		t.Errorf("stderr does not have the notice %q:\n%s", want, stderr.String())
	}

	raw, err := os.ReadFile(filepath.Join(repoDir, "SHIPNOTES.md"))
	if err != nil {
		t.Fatal(err)
	}

	if got := string(raw); !strings.HasPrefix(got, "## Changelog\n\n- ") || strings.Contains(got, "###") ||
		strings.Count(got, "\n- ") != 3 {
		t.Errorf("SHIPNOTES.md should list the three commits flat, with no heading:\n%s", got)
	}
}

// Without .shipnotes.yml, the local file or a flag still layers over the
// default config.
func TestRunWithoutConfigLayersOverTheDefault(t *testing.T) {
	const groups = `[{"name":"Features"}]`

	const routing = `[{"subject":"/^feat/i","actions":[{"add_group":"Features"}]}]`

	tests := map[string]struct {
		local string
		flags []string
	}{
		"the local file": {local: "groups: " + groups + "\nrouting: " + routing + "\n"},
		"flags":          {flags: []string{"--groups=" + groups, "--routing=" + routing}},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			repoDir := releaseRepo(t)
			if err := os.Remove(filepath.Join(repoDir, ".shipnotes.yml")); err != nil {
				t.Fatal(err)
			}

			if test.local != "" {
				if err := os.WriteFile(filepath.Join(repoDir, ".shipnotes.local.yml"), []byte(test.local), 0o600); err != nil {
					t.Fatal(err)
				}
			}

			notes := runJSON(t, repoDir, test.flags...)

			if !slices.Equal(notes.GroupsOrder, []string{"Features"}) || len(notes.Groups["Features"].Commits) != 1 {
				t.Errorf("groups_order = %v, groups = %+v; want the feat commit in Features", notes.GroupsOrder, notes.Groups)
			}
		})
	}
}

func TestRunRejectsV1Flag(t *testing.T) {
	if code := Run([]string{"--jql=x"}, "test", io.Discard, io.Discard); code == 0 {
		t.Fatal("exit code = 0, want a failure for a removed v1 flag")
	}
}

// pullRequestRepo is releaseRepo plus a `feat: d (#1)` commit whose pull
// request #1 the bare remote publishes, the way GitHub does. Git is told to
// read https://github.com/acme/widgets from that bare remote, so no test
// touches the network.
func pullRequestRepo(t *testing.T) (repoDir string) {
	t.Helper()

	repoDir = releaseRepo(t)
	remote := filepath.Join(filepath.Dir(repoDir), "remote.git")

	gitRun(t, repoDir, "commit", "--quiet", "--allow-empty", "-m", "feat: d (#1)")
	gitRun(t, repoDir, "push", "--quiet", "origin", "HEAD:refs/pull/1/head")
	gitRun(t, repoDir, "config", "url."+remote+".insteadOf", "https://github.com/acme/widgets")

	return repoDir
}

// With the github_markdown_links preprocessor on, a "(#1)" whose pull request exists becomes
// a Markdown link in the notes.
func TestRunEndToEndReplacesPullRequestLinks(t *testing.T) {
	repoDir := pullRequestRepo(t)

	notes := runJSON(t, repoDir, "--github.repo=acme/widgets", githubLinksOn)

	want := "feat: d [(#1)](https://github.com/acme/widgets/pull/1)"
	if !slices.Contains(notes.topics(), want) {
		t.Errorf("topics = %v, want one equal to %q", notes.topics(), want)
	}
}

// githubLinksOn turns the github_markdown_links preprocessor on for one run.
const githubLinksOn = `--preprocessors=["github_markdown_links"]`

// GitHub links need a github.com repository: on another host they stop the
// run, while with the preprocessor off the same repository only warns.
func TestRunGithubLinksNeedGitHub(t *testing.T) {
	repoDir := releaseRepo(t)
	gitlab := "--github.repo=https://gitlab.com/acme/widgets"

	if code := Run([]string{"--repo-dir", repoDir, gitlab, githubLinksOn}, "test", io.Discard, io.Discard); code == 0 {
		t.Error("github_markdown_links on gitlab.com: exit code = 0, want a failure")
	}

	if _, err := os.Stat(filepath.Join(repoDir, "SHIPNOTES.md")); err == nil {
		t.Error("notes were written despite the failed GitHub check")
	}

	if code := Run([]string{"--repo-dir", repoDir, gitlab}, "test", io.Discard, io.Discard); code != 0 {
		t.Errorf("gitlab.com with the preprocessor off: exit code = %d, want 0", code)
	}
}

// When git cannot run or refuses the repository, the run stops with the real
// reason, with and without a <ref>, instead of a message about the ref or the tag.
func TestRunShowsWhyGitCannotReadTheRepository(t *testing.T) {
	tests := map[string]struct {
		breakGit func(t *testing.T, repoDir string)
		want     []string
	}{
		"repository of another user": {
			breakGit: func(t *testing.T, _ string) {
				t.Helper()
				t.Setenv("GIT_TEST_ASSUME_DIFFERENT_OWNER", "1")
			},
			want: []string{"detected dubious ownership in repository", "git config --global --add safe.directory"},
		},
		"git not installed": {
			breakGit: func(t *testing.T, _ string) {
				t.Helper()
				t.Setenv("PATH", t.TempDir())
			},
			want: []string{"the git command was not found"},
		},
		"not a repository": {
			breakGit: func(t *testing.T, repoDir string) {
				t.Helper()
				t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(repoDir))

				if err := os.RemoveAll(filepath.Join(repoDir, ".git")); err != nil {
					t.Fatal(err)
				}
			},
			want: []string{"not a git repository"},
		},
	}

	for name, test := range tests {
		for run, ref := range map[string][]string{"with a ref": {"HEAD~1"}, "without a ref": nil} {
			t.Run(name+" "+run, func(t *testing.T) {
				repoDir := releaseRepo(t)
				test.breakGit(t, repoDir)

				var stderr strings.Builder

				code := Run(append([]string{"--repo-dir", repoDir}, ref...), "test", io.Discard, &stderr)
				if code != exitError {
					t.Errorf("exit code = %d, want %d", code, exitError)
				}

				for _, want := range test.want {
					if !strings.Contains(stderr.String(), want) {
						t.Errorf("the messages do not contain %q:\n%s", want, stderr.String())
					}
				}

				for _, wrong := range []string{"invalid commit hash", "no release tag", "No GitHub repository"} {
					if strings.Contains(stderr.String(), wrong) {
						t.Errorf("the messages contain %q, which is not the reason:\n%s", wrong, stderr.String())
					}
				}
			})
		}
	}
}

// In a repository that git can read, a ref that names no commit is still the
// "invalid commit hash" error.
func TestRunRejectsARefThatIsNotACommit(t *testing.T) {
	repoDir := releaseRepo(t)

	var stderr strings.Builder

	if code := Run([]string{"HEAD~50", "--repo-dir", repoDir}, "test", io.Discard, &stderr); code != exitError {
		t.Errorf("exit code = %d, want %d", code, exitError)
	}

	if want := "invalid commit hash: HEAD~50. The commit does not exist"; !strings.Contains(stderr.String(), want) {
		t.Errorf("the messages do not contain %q:\n%s", want, stderr.String())
	}
}

// With no github.repo and a remote that is not a GitHub URL, GitHub links stop
// the run.
func TestRunGithubLinksWithoutAnyRepository(t *testing.T) {
	repoDir := releaseRepo(t)

	if code := Run([]string{"--repo-dir", repoDir, githubLinksOn}, "test", io.Discard, io.Discard); code == 0 {
		t.Error("exit code = 0, want a failure when no GitHub repository is found")
	}
}

// When the pull requests cannot be read, the run fails rather than writing
// notes without links.
func TestRunGithubLinksUnreachableRemote(t *testing.T) {
	repoDir := pullRequestRepo(t)
	missing := filepath.Join(t.TempDir(), "no-such-repo")
	gitRun(t, repoDir, "config", "--unset-all", "url."+filepath.Join(filepath.Dir(repoDir), "remote.git")+".insteadOf")
	gitRun(t, repoDir, "config", "url."+missing+".insteadOf", "https://github.com/acme/widgets")

	args := []string{"--repo-dir", repoDir, "--github.repo=acme/widgets", githubLinksOn}
	if code := Run(args, "test", io.Discard, io.Discard); code == 0 {
		t.Fatal("exit code = 0, want a failure")
	}

	if _, err := os.Stat(filepath.Join(repoDir, "SHIPNOTES.md")); err == nil {
		t.Error("notes were written despite the unreadable pull requests")
	}
}

// A commit's gate failure names its short hash and topic; a missing ticket's
// names its key and title.
func TestGateFailureLine(t *testing.T) {
	model := notes.ReleaseNotes{
		Commits: map[string]notes.Commit{"abc1234full": {ShortHash: "abc1234", Topic: "fix: login"}},
		Tickets: map[string]notes.Ticket{"FE-9": {Key: "FE-9", Title: "Document the API"}},
	}

	tests := map[string]struct {
		failure notes.GateFailure
		want    string
	}{
		"commit": {
			failure: notes.GateFailure{Check: notes.GateRule, Reason: "needs a ticket", Commit: "abc1234full"},
			want:    "   needs a ticket: abc1234 fix: login",
		},
		"ticket": {
			failure: notes.GateFailure{Check: notes.GateMissingTickets, Reason: "missing", Ticket: "FE-9"},
			want:    "   missing: FE-9 Document the API",
		},
	}

	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			if got := gateFailureLine(model, test.failure); got != test.want {
				t.Errorf("gateFailureLine = %q, want %q", got, test.want)
			}
		})
	}
}

// printNotices keeps the order and puts the warning sign on
// warnings only; the console wording users saw before must not change.
func TestPrintNotices(t *testing.T) {
	t.Parallel()

	var out bytes.Buffer

	printNotices(terminal.New(&out), []report.Notice{
		warning("No GitHub repository found."),
		note("Reading already-released work from origin/main."),
	})

	want := "⚠️  No GitHub repository found.\nReading already-released work from origin/main.\n"
	if out.String() != want {
		t.Errorf("printed %q, want %q", out.String(), want)
	}
}

// The JSON $schema names the release tag, or master for a dev build, which has none.
func TestOutputSchemaURL(t *testing.T) {
	t.Parallel()

	const base = "https://raw.githubusercontent.com/alexander-danilenko/shipnotes/"

	tests := map[string]string{
		"1.2.0": base + "v1.2.0/schema/shipnotes-output.schema.json",
		"dev":   base + "master/schema/shipnotes-output.schema.json",
	}
	for version, want := range tests {
		if got := outputSchemaURL(version); got != want {
			t.Errorf("outputSchemaURL(%q) = %q, want %q", version, got, want)
		}
	}
}

// runStreams runs shipnotes and returns its exit code and what it wrote to
// stdout and to stderr.
func runStreams(args ...string) (code int, stdout, stderr string) {
	var out, errOut bytes.Buffer

	code = Run(args, "test", &out, &errOut)

	return code, out.String(), errOut.String()
}

// With -o -, stdout holds exactly the bytes a file would get, the messages go
// to stderr, and no file is written.
func TestRunDashOutputWritesOnlyTheNotesToStdout(t *testing.T) {
	repoDir := releaseRepo(t)

	code, stdout, stderr := runStreams("--repo-dir", repoDir, "-o", "-")
	if code != 0 {
		t.Fatalf("exit code = %d, want 0; stderr:\n%s", code, stderr)
	}

	if !strings.Contains(stderr, "Release Notes Generator") || !strings.Contains(stderr, "Written to: stdout") {
		t.Errorf("stderr should hold the banner and the status line:\n%s", stderr)
	}

	for _, name := range []string{"-", "SHIPNOTES.md"} {
		if _, err := os.Stat(filepath.Join(repoDir, name)); err == nil {
			t.Errorf("%s was written; -o - must write no file", name)
		}
	}

	if code := Run([]string{"--repo-dir", repoDir, "-o", "file.md"}, "test", io.Discard, io.Discard); code != 0 {
		t.Fatalf("file run exit code = %d, want 0", code)
	}

	file, err := os.ReadFile(filepath.Join(repoDir, "file.md"))
	if err != nil {
		t.Fatal(err)
	}

	if stdout != string(file) {
		t.Errorf("stdout differs from the file:\nstdout: %q\nfile:   %q", stdout, file)
	}
}

// --format=json -o - puts a parseable JSON document on stdout.
func TestRunDashOutputJSON(t *testing.T) {
	repoDir := releaseRepo(t)

	code, stdout, stderr := runStreams("--repo-dir", repoDir, "--format=json", "-o", "-")
	if code != 0 {
		t.Fatalf("exit code = %d, want 0; stderr:\n%s", code, stderr)
	}

	var notes jsonNotes
	if err := json.Unmarshal([]byte(stdout), &notes); err != nil {
		t.Fatalf("stdout is not valid JSON: %v\n%s", err, stdout)
	}

	if want := []string{"chore: c", "feat: a", "fix: b"}; !slices.Equal(notes.topics(), want) {
		t.Errorf("commits = %v, want %v", notes.topics(), want)
	}
}

// --workdir keeps the commits of the folder. The three numbers go to stderr and,
// with the folders, into the JSON output, and stdout holds only the notes.
func TestRunWorkdir(t *testing.T) {
	repoDir := releaseRepo(t) // three more commits, which change no file

	for _, folder := range []string{"backend", "backend-old"} {
		if err := os.Mkdir(filepath.Join(repoDir, folder), 0o700); err != nil {
			t.Fatal(err)
		}

		if err := os.WriteFile(filepath.Join(repoDir, folder, "a.go"), []byte(folder), 0o600); err != nil {
			t.Fatal(err)
		}

		gitRun(t, repoDir, "add", folder)
		gitRun(t, repoDir, "commit", "--quiet", "-m", "feat: "+folder)
	}

	code, stdout, stderr := runStreams("--repo-dir", repoDir, "--format=json", "-o", "-",
		"--workdir", "./backend/", "--workdir", filepath.Join(repoDir, "docs"))
	if code != 0 {
		t.Fatalf("exit code = %d, want 0; stderr:\n%s", code, stderr)
	}

	var output struct {
		jsonNotes

		Run notes.Run `json:"run"`
	}
	if err := json.Unmarshal([]byte(stdout), &output); err != nil {
		t.Fatalf("stdout is not valid JSON: %v\n%s", err, stdout)
	}

	if want := []string{"feat: backend"}; !slices.Equal(output.topics(), want) {
		t.Errorf("commits = %q, want %q", output.topics(), want)
	}

	if want := []string{"backend", "docs"}; !slices.Equal(output.Run.Workdirs, want) {
		t.Errorf("run.workdirs = %q, want %q", output.Run.Workdirs, want)
	}

	if got := [3]int{output.Run.CommitsInRange, output.Run.CommitsFilteredOut, output.Run.CommitsSelected}; got != [3]int{5, 4, 1} {
		t.Errorf("numbers in run = %v, want 5, 4 and 1", got)
	}

	for _, want := range []string{"Commits: 5 in the range, 4 filtered out", "1 for the release notes", "notes for 1 commits"} {
		if !strings.Contains(stderr, want) {
			t.Errorf("stderr does not hold %q:\n%s", want, stderr)
		}
	}
}

// An absolute folder that reaches the repository through a symlink is not below
// the repository directory by name, but git still finds it.
func TestRunWorkdirThroughASymlink(t *testing.T) {
	repoDir := releaseRepo(t)

	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(repoDir, link); err != nil {
		t.Skipf("cannot create a symlink: %v", err)
	}

	gitRun(t, repoDir, "add", ".shipnotes.yml")
	gitRun(t, repoDir, "commit", "--quiet", "-m", "chore: add the config")

	if got, want := runJSON(t, repoDir, "--workdir", link).topics(), []string{"chore: add the config"}; !slices.Equal(got, want) {
		t.Errorf("commits = %q, want %q", got, want)
	}
}

func TestRunRejectsAWorkdirOutsideTheRepository(t *testing.T) {
	repoDir := releaseRepo(t)

	for _, folder := range []string{"../other", t.TempDir()} {
		code, _, stderr := runStreams("--repo-dir", repoDir, "--workdir", folder)
		if code != exitError || !strings.Contains(stderr, "--workdir") || !strings.Contains(stderr, "outside repository") {
			t.Errorf("--workdir %s: exit code %d, stderr:\n%s", folder, code, stderr)
		}
	}
}

// A default run still writes SHIPNOTES.md, and every message goes to stderr.
func TestRunDefaultOutputKeepsStdoutEmpty(t *testing.T) {
	repoDir := releaseRepo(t)

	code, stdout, stderr := runStreams("--repo-dir", repoDir)
	if code != 0 {
		t.Fatalf("exit code = %d, want 0; stderr:\n%s", code, stderr)
	}

	if stdout != "" {
		t.Errorf("stdout = %q, want it empty", stdout)
	}

	if !strings.Contains(stderr, "Written to: ") {
		t.Errorf("stderr should hold the status line:\n%s", stderr)
	}

	if _, err := os.Stat(filepath.Join(repoDir, "SHIPNOTES.md")); err != nil {
		t.Errorf("SHIPNOTES.md: %v", err)
	}
}

// --version and --help are the output asked for, so they go to stdout.
func TestRunVersionAndHelpPrintToStdout(t *testing.T) {
	code, stdout, stderr := runStreams("--version")
	if code != 0 || stdout != "shipnotes test\n" || stderr != "" {
		t.Errorf("--version: code %d, stdout %q, stderr %q", code, stdout, stderr)
	}

	code, stdout, stderr = runStreams("--help")
	if code != 0 || !strings.Contains(stdout, "Usage:") || stderr != "" {
		t.Errorf("--help: code %d, stderr %q, stdout:\n%s", code, stderr, stdout)
	}
}
