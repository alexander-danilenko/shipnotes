package fileoutput_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/alexander-danilenko/shipnotes/internal/infrastructure/fileoutput"
)

// resolvedTempDir returns a fresh temporary directory with its symlinks
// resolved. On macOS t.TempDir() sits under /var, a symlink to /private/var,
// and Write reports resolved paths, so expectations must be resolved too.
func resolvedTempDir(t *testing.T) string {
	t.Helper()

	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatalf("resolve temp dir: %v", err)
	}

	return dir
}

// write runs Write and fails the test on an error.
func write(t *testing.T, content, target string) string {
	t.Helper()

	path, err := fileoutput.New().Write(content, target)
	if err != nil {
		t.Fatalf("write %q: %v", target, err)
	}

	return path
}

// assertContent fails the test unless the file at path holds want.
func assertContent(t *testing.T, path, want string) {
	t.Helper()

	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %q: %v", path, err)
	}

	if string(got) != want {
		t.Errorf("content of %q: got %q, want %q", path, got, want)
	}
}

func TestWriteReturnsAbsolutePathAndWritesContent(t *testing.T) {
	dir := resolvedTempDir(t)
	target := filepath.Join(dir, "out.md")

	path := write(t, "notes", target)

	if !filepath.IsAbs(path) {
		t.Errorf("returned path %q is not absolute", path)
	}

	if path != target {
		t.Errorf("returned path: got %q, want %q", path, target)
	}

	assertContent(t, target, "notes")
}

func TestWriteCreatesMissingParentDirectories(t *testing.T) {
	dir := resolvedTempDir(t)
	target := filepath.Join(dir, "a", "b", "c", "out.md")

	path := write(t, "notes", target)

	if path != target {
		t.Errorf("returned path: got %q, want %q", path, target)
	}

	assertContent(t, target, "notes")
}

func TestWriteOverwritesExistingFile(t *testing.T) {
	dir := resolvedTempDir(t)
	target := filepath.Join(dir, "out.md")

	if err := os.WriteFile(target, []byte("old content that is longer"), 0o600); err != nil {
		t.Fatalf("seed file: %v", err)
	}

	write(t, "new", target)

	assertContent(t, target, "new")
}

func TestWriteResolvesRelativeTargetAgainstCurrentDirectory(t *testing.T) {
	dir := resolvedTempDir(t)
	t.Chdir(dir)

	path := write(t, "notes", "out.md")

	want := filepath.Join(dir, "out.md")
	if path != want {
		t.Errorf("returned path: got %q, want %q", path, want)
	}

	assertContent(t, want, "notes")
}

func TestWriteReturnsPathWithParentSymlinkResolved(t *testing.T) {
	dir := resolvedTempDir(t)
	realDir := filepath.Join(dir, "real")

	if err := os.Mkdir(realDir, 0o750); err != nil {
		t.Fatalf("make real dir: %v", err)
	}

	linkDir := filepath.Join(dir, "link")
	if err := os.Symlink(realDir, linkDir); err != nil {
		t.Fatalf("symlink dir: %v", err)
	}

	path := write(t, "notes", filepath.Join(linkDir, "out.md"))

	want := filepath.Join(realDir, "out.md")
	if path != want {
		t.Errorf("returned path: got %q, want %q", path, want)
	}

	assertContent(t, want, "notes")
}

func TestWriteThroughSymlinkedTargetKeepsTheLink(t *testing.T) {
	dir := resolvedTempDir(t)
	realFile := filepath.Join(dir, "real.md")

	if err := os.WriteFile(realFile, []byte("old"), 0o600); err != nil {
		t.Fatalf("seed real file: %v", err)
	}

	linkFile := filepath.Join(dir, "link.md")
	if err := os.Symlink(realFile, linkFile); err != nil {
		t.Fatalf("symlink file: %v", err)
	}

	write(t, "notes", linkFile)

	info, err := os.Lstat(linkFile)
	if err != nil {
		t.Fatalf("lstat link: %v", err)
	}

	if info.Mode()&os.ModeSymlink == 0 {
		t.Errorf("%q is no longer a symlink", linkFile)
	}

	assertContent(t, realFile, "notes")
}

func TestWriteFailsWhenParentIsAFile(t *testing.T) {
	dir := resolvedTempDir(t)
	parent := filepath.Join(dir, "file.txt")

	if err := os.WriteFile(parent, []byte("x"), 0o600); err != nil {
		t.Fatalf("seed parent file: %v", err)
	}

	_, err := fileoutput.New().Write("notes", filepath.Join(parent, "out.md"))
	if err == nil {
		t.Fatal("expected an error when the parent path is a regular file")
	}
}

// The application joins an empty output path onto the repository directory,
// so a caller that passes one ends up here and gets the OS error.
func TestWriteFailsWhenTargetIsADirectory(t *testing.T) {
	dir := resolvedTempDir(t)

	_, err := fileoutput.New().Write("notes", dir)
	if err == nil {
		t.Fatal("expected an error when the target is a directory")
	}
}
