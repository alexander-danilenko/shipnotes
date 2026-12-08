package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseDotEnvLine(t *testing.T) {
	tests := []struct {
		name      string
		line      string
		wantKey   string
		wantValue string
		wantOK    bool
	}{
		{name: "simple", line: "FOO=bar", wantKey: "FOO", wantValue: "bar", wantOK: true},
		{name: "spaces trimmed", line: "  FOO = bar  ", wantKey: "FOO", wantValue: "bar", wantOK: true},
		{name: "export prefix", line: "export FOO=bar", wantKey: "FOO", wantValue: "bar", wantOK: true},
		{name: "double quotes", line: `FOO="quoted value"`, wantKey: "FOO", wantValue: "quoted value", wantOK: true},
		{name: "single quotes", line: `FOO='single'`, wantKey: "FOO", wantValue: "single", wantOK: true},
		{name: "empty value", line: "FOO=", wantKey: "FOO", wantValue: "", wantOK: true},
		{name: "value with equals", line: "URL=https://x?a=b", wantKey: "URL", wantValue: "https://x?a=b", wantOK: true},
		{name: "comment", line: "# a comment", wantOK: false},
		{name: "blank", line: "   ", wantOK: false},
		{name: "no equals", line: "JUSTTEXT", wantOK: false},
		{name: "no name", line: "=value", wantOK: false},
		{name: "unbalanced quote kept", line: `FOO="open`, wantKey: "FOO", wantValue: `"open`, wantOK: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			key, value, ok := parseDotEnvLine(tc.line)
			if ok != tc.wantOK {
				t.Fatalf("ok: got %v, want %v", ok, tc.wantOK)
			}

			if !ok {
				return
			}

			if key != tc.wantKey || value != tc.wantValue {
				t.Errorf("got (%q, %q), want (%q, %q)", key, value, tc.wantKey, tc.wantValue)
			}
		})
	}
}

func TestLoadEnvFiles(t *testing.T) {
	base := t.TempDir()
	home := t.TempDir()
	t.Setenv("HOME", home)

	write := func(path, body string) {
		t.Helper()

		if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
			t.Fatalf("write %s: %v", path, err)
		}
	}

	write(filepath.Join(base, ".env.local"), "ENVF_FIRST=local\n")
	write(filepath.Join(base, ".env"), "ENVF_FIRST=shared\nENVF_SHARED=shared\nENVF_REAL=file\n")
	write(filepath.Join(home, ".env.home"), "ENVF_HOME=home\n")

	absolute := filepath.Join(t.TempDir(), "abs.env")
	write(absolute, "ENVF_ABS=abs\n")

	t.Setenv("ENVF_REAL", "real")
	// os.Setenv inside the loader is not undone by t.Setenv, so clean up.
	t.Cleanup(func() {
		for _, name := range []string{"ENVF_FIRST", "ENVF_SHARED", "ENVF_HOME", "ENVF_ABS"} {
			_ = os.Unsetenv(name)
		}
	})

	paths := []string{".env.local", ".env", "~/.env.home", absolute, "missing.env", "~/missing.env"}
	if err := loadEnvFiles(base, paths); err != nil {
		t.Fatalf("loadEnvFiles: %v", err)
	}

	want := map[string]string{
		"ENVF_FIRST":  "local", // the first file listed wins
		"ENVF_SHARED": "shared",
		"ENVF_REAL":   "real", // a real environment variable wins over every file
		"ENVF_HOME":   "home", // ~/ is the home folder
		"ENVF_ABS":    "abs",  // an absolute path is used as is
	}
	for name, value := range want {
		if got := os.Getenv(name); got != value {
			t.Errorf("%s = %q, want %q", name, got, value)
		}
	}
}

func TestLoadEnvFileUnreadableIsError(t *testing.T) {
	// A line longer than bufio.Scanner's 64 KiB limit stops the scan mid-file.
	path := filepath.Join(t.TempDir(), "long.env")
	content := "LONG_VAR=" + strings.Repeat("x", 70*1024) + "\n"

	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write env file: %v", err)
	}

	if err := loadEnvFile(path); err == nil {
		t.Fatal("expected an error for an env file that cannot be read to the end")
	}
}

func TestLoadEnvFileDirectoryIsError(t *testing.T) {
	if err := loadEnvFile(t.TempDir()); err == nil {
		t.Fatal("expected an error for an env file path that is a directory")
	}
}
