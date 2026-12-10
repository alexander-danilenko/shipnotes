package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// goldenPath is the absolute path of a file in testdata/golden. It must be
// absolute: render reads a relative input path inside --repo-dir.
func goldenPath(name string) string {
	path, err := filepath.Abs(filepath.Join("..", "..", "testdata", "golden", name))
	if err != nil {
		panic(err)
	}

	return path
}

// Gather once with --format=json, then render the saved document: the notes
// reach stdout alone, and the messages stay on stderr.
func TestRenderSavedJSONToStdout(t *testing.T) {
	repoDir := releaseRepo(t)

	if code, _, stderr := runStreams("--repo-dir", repoDir, "--format=json", "-o", "notes.json"); code != 0 {
		t.Fatalf("gather exit code = %d; stderr:\n%s", code, stderr)
	}

	code, stdout, stderr := runStreams("render", filepath.Join(repoDir, "notes.json"), "--repo-dir", repoDir, "-o", "-")
	if code != 0 {
		t.Fatalf("render exit code = %d; stderr:\n%s", code, stderr)
	}

	for _, topic := range []string{"feat: a", "fix: b", "chore: c"} {
		if !strings.Contains(stdout, topic) {
			t.Errorf("stdout misses %q:\n%s", topic, stdout)
		}
	}

	if strings.Contains(stdout, "Release Notes Generator") || !strings.Contains(stderr, "Written to: stdout") {
		t.Errorf("messages must go to stderr only:\nstdout:\n%s\nstderr:\n%s", stdout, stderr)
	}
}

// With no config file, render uses the default config's built-in template,
// and a JSON golden renders to exactly its Markdown golden.
func TestRenderWithoutConfigUsesTheBuiltInTemplate(t *testing.T) {
	isolateEnv(t)

	dir := t.TempDir()

	code, stdout, stderr := runStreams("render", goldenPath("multi_group.json.golden"), "--repo-dir", dir, "-o", "-")
	if code != 0 {
		t.Fatalf("exit code = %d; stderr:\n%s", code, stderr)
	}

	want, err := os.ReadFile(goldenPath("multi_group.golden"))
	if err != nil {
		t.Fatal(err)
	}

	if stdout != string(want) {
		t.Errorf("stdout differs from multi_group.golden:\n%s", stdout)
	}

	if !strings.Contains(stderr, "No .shipnotes.yml found; using an empty config.") {
		t.Errorf("stderr should note the missing config:\n%s", stderr)
	}
}

// --template wins over markdown.template, and a relative --template and -o are inside the repository.
// An empty --template file is an error, like an empty markdown.template, and
// writes nothing.
func TestRenderRejectsAnEmptyTemplateFile(t *testing.T) {
	isolateEnv(t)

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "empty.tmpl"), nil, 0o600); err != nil {
		t.Fatal(err)
	}

	code, stdout, stderr := runStreams("render", goldenPath("multi_group.json.golden"), "--repo-dir", dir,
		"--template", "empty.tmpl", "-o", "-")
	if code == 0 || stdout != "" || !strings.Contains(stderr, "--template empty.tmpl: the file is empty") {
		t.Errorf("code %d, stdout %q, stderr:\n%s\nwant a failure naming the empty --template", code, stdout, stderr)
	}
}

func TestRenderTemplateFlagWins(t *testing.T) {
	isolateEnv(t)

	dir := t.TempDir()
	config := "markdown:\n  template: \"from the config\\n\"\n"

	if err := os.WriteFile(filepath.Join(dir, ".shipnotes.yml"), []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}

	templatePath := filepath.Join(dir, "qa.tmpl")
	if err := os.WriteFile(templatePath, []byte("{{ .generated_at }}\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	input := goldenPath("multi_group.json.golden")

	if code, stdout, stderr := runStreams("render", input, "--repo-dir", dir, "-o", "-"); code != 0 || stdout != "from the config\n" {
		t.Errorf("config template: code %d, stdout %q, stderr:\n%s", code, stdout, stderr)
	}

	// Run from another folder: a relative --template, like -o, is inside the repository.
	t.Chdir(t.TempDir())

	code, _, stderr := runStreams("render", input, "--repo-dir", dir, "--template", "qa.tmpl", "-o", "out.md")
	if code != 0 {
		t.Fatalf("exit code = %d; stderr:\n%s", code, stderr)
	}

	got, err := os.ReadFile(filepath.Join(dir, "out.md"))
	if err != nil || string(got) != "2026-12-08T10:30:00Z\n" {
		t.Errorf("out.md = %q (%v), want the generated_at the document holds", got, err)
	}
}

// render loads the config with all three gates, so with Jira enabled the
// credentials are required even though render never calls Jira.
func TestRenderKeepsTheJiraCredentialGate(t *testing.T) {
	isolateEnv(t)

	dir := t.TempDir()
	config := "jira:\n  enabled: true\n  base_url: https://example.atlassian.net\n  commit_subject_regex: /[A-Z]+-[0-9]+/\n"

	if err := os.WriteFile(filepath.Join(dir, ".shipnotes.yml"), []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}

	code, stdout, stderr := runStreams("render", goldenPath("multi_group.json.golden"), "--repo-dir", dir, "-o", "-")
	if code != 1 || stdout != "" || !strings.Contains(stderr, "jira.token") {
		t.Errorf("code %d, stdout %q; want 1 and a jira.token problem on stderr:\n%s", code, stdout, stderr)
	}
}

// resolveRepoPath serves both the -o output and render's input.
func TestResolveRepoPath(t *testing.T) {
	repoDir := filepath.Join(string(filepath.Separator), "repo")
	absolute := filepath.Join(string(filepath.Separator), "tmp", "notes.json")

	tests := []struct{ use, path, want string }{
		{"output relative", "SHIPNOTES.md", filepath.Join(repoDir, "SHIPNOTES.md")},
		{"output nested relative", filepath.Join("docs", "notes.md"), filepath.Join(repoDir, "docs", "notes.md")},
		{"output absolute", absolute, absolute},
		{"output stdout", "-", "-"},
		{"input relative", "SHIPNOTES.json", filepath.Join(repoDir, "SHIPNOTES.json")},
		{"input absolute", absolute, absolute},
		{"input stdin", "-", "-"},
		{"template relative", "qa.tmpl", filepath.Join(repoDir, "qa.tmpl")},
		{"template absolute", absolute, absolute},
	}

	for _, tc := range tests {
		if got := resolveRepoPath(repoDir, tc.path); got != tc.want {
			t.Errorf("%s: resolveRepoPath(%q) = %q, want %q", tc.use, tc.path, got, tc.want)
		}
	}
}

// From a subfolder, `render SHIPNOTES.json` reads the file the gather wrote at
// the repository root, as the documented loop promises.
func TestRenderRelativeInputIsInsideTheRepository(t *testing.T) {
	repoDir := releaseRepo(t)

	if code, _, stderr := runStreams("--repo-dir", repoDir, "--format=json"); code != 0 {
		t.Fatalf("gather exit code = %d; stderr:\n%s", code, stderr)
	}

	t.Chdir(t.TempDir())

	code, stdout, stderr := runStreams("render", "SHIPNOTES.json", "--repo-dir", repoDir, "-o", "-")
	if code != 0 || !strings.Contains(stdout, "feat: a") {
		t.Errorf("code %d, stdout %q, stderr:\n%s", code, stdout, stderr)
	}
}

// `render -` reads the document from standard input.
func TestRenderDashReadsStdin(t *testing.T) {
	isolateEnv(t)

	input, err := os.Open(goldenPath("multi_group.json.golden"))
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = input.Close() })

	// newRenderModule reads os.Stdin; swap it for the golden file for this test.
	stdin := os.Stdin
	os.Stdin = input

	t.Cleanup(func() { os.Stdin = stdin })

	code, stdout, stderr := runStreams("render", "-", "--repo-dir", t.TempDir(), "-o", "-")

	want, err := os.ReadFile(goldenPath("multi_group.golden"))
	if err != nil {
		t.Fatal(err)
	}

	if code != 0 || stdout != string(want) {
		t.Errorf("code %d, stdout differs from multi_group.golden:\n%s\nstderr:\n%s", code, stdout, stderr)
	}
}

func TestMajorVersion(t *testing.T) {
	for version, want := range map[string]string{DevVersion: "", "1.2.0": "1", "12.0.3": "12"} {
		if got := majorVersion(version); got != want {
			t.Errorf("majorVersion(%q) = %q, want %q", version, got, want)
		}
	}
}

// A release build refuses a document whose $schema pins another major version.
func TestRenderReleaseBuildRefusesAnotherMajor(t *testing.T) {
	isolateEnv(t)

	dir := t.TempDir()
	input := filepath.Join(dir, "notes.json")
	document := `{"$schema": "` + outputSchemaURL("2.0.0") + `"}`

	if err := os.WriteFile(input, []byte(document), 0o600); err != nil {
		t.Fatal(err)
	}

	var out, errOut strings.Builder

	code := Run([]string{"render", input, "--repo-dir", dir, "-o", "-"}, "1.4.0", &out, &errOut)
	if code != 1 || out.Len() != 0 || !strings.Contains(errOut.String(), "written by shipnotes v2") {
		t.Errorf("code %d, stdout %q, stderr:\n%s", code, out.String(), errOut.String())
	}

	if code := Run([]string{"render", input, "--repo-dir", dir, "-o", "-"}, "2.1.0", &out, &errOut); code != 0 {
		t.Errorf("a v2 build must read a v2 document; code %d, stderr:\n%s", code, errOut.String())
	}
}

// A bad document or a bad template exits 1 and names the culprit.
func TestRenderErrorsNameTheirSource(t *testing.T) {
	isolateEnv(t)

	dir := t.TempDir()
	input := filepath.Join(dir, "notes.json")

	if err := os.WriteFile(input, []byte(`{"summary": "added by an LLM"}`), 0o600); err != nil {
		t.Fatal(err)
	}

	code, _, stderr := runStreams("render", input, "--repo-dir", dir, "-o", "-")
	if code != 1 || !strings.Contains(stderr, input) || !strings.Contains(stderr, `unknown field "summary"`) {
		t.Errorf("unknown key: code %d, stderr:\n%s", code, stderr)
	}

	templatePath := filepath.Join(dir, "broken.tmpl")
	if err := os.WriteFile(templatePath, []byte("line one\n{{ if }}\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	code, _, stderr = runStreams("render", goldenPath("multi_group.json.golden"), "--repo-dir", dir, "--template", templatePath)
	if code != 1 || !strings.Contains(stderr, "--template "+templatePath+": template line 2") {
		t.Errorf("broken template: code %d, stderr:\n%s", code, stderr)
	}
}
