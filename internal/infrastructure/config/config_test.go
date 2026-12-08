package config_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/alexander-danilenko/shipnotes/internal/infrastructure/config"
)

// envFileVar is the variable the env-file tests read. It is not a config key,
// so no other test or override sees it.
const envFileVar = "SHIPNOTES_TEST_ENV_FILE_VALUE"

// repoWithEnvFiles writes a config and the named env files (each setting
// envFileVar to its own name) into a temp repo root and loads the config.
func repoWithEnvFiles(t *testing.T, configBody string, envFiles ...string) config.Files {
	t.Helper()

	// LoadEnvFiles writes into the real environment via os.Setenv, which
	// t.Setenv cannot restore, so unset the variable when the test finishes.
	t.Cleanup(func() { _ = os.Unsetenv(envFileVar) })

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ".shipnotes.yml"), []byte(configBody), 0o600); err != nil {
		t.Fatal(err)
	}

	for _, name := range envFiles {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(envFileVar+"="+name+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	files, err := config.LoadFiles(dir)
	if err != nil {
		t.Fatalf("LoadFiles: %v", err)
	}

	return files
}

func TestLoadEnvFiles(t *testing.T) {
	tests := []struct {
		name      string
		config    string
		envFiles  []string
		overrides []string // flag arguments
		want      string
	}{
		{name: "default is .env", config: "groups: []\n", envFiles: []string{".env"}, want: ".env"},
		{
			name:     "first listed file wins",
			config:   "env_files: [.env.local, .env]\n",
			envFiles: []string{".env.local", ".env"},
			want:     ".env.local",
		},
		{
			name:     "an empty list loads nothing",
			config:   "env_files: []\n",
			envFiles: []string{".env"},
			want:     "",
		},
		{
			name:      "a flag override replaces the list",
			config:    "env_files: [.env]\n",
			envFiles:  []string{".env", ".env.ci"},
			overrides: []string{`--env_files=[".env.ci"]`},
			want:      ".env.ci",
		},
		{
			name:      "a prepended file wins over the listed ones",
			config:    "env_files: [.env]\n",
			envFiles:  []string{".env", ".env.ci"},
			overrides: []string{`--env_files^=[".env.ci"]`},
			want:      ".env.ci",
		},
		{
			name:      "an appended file loses to the listed ones",
			config:    "env_files: [.env]\n",
			envFiles:  []string{".env", ".env.ci"},
			overrides: []string{`--env_files+=[".env.ci"]`},
			want:      ".env",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			files := repoWithEnvFiles(t, test.config, test.envFiles...)

			var overrides []config.Override

			for _, arg := range test.overrides {
				override, ok := config.FlagOverride(arg)
				if !ok {
					t.Fatalf("FlagOverride(%q) not recognized", arg)
				}

				overrides = append(overrides, override)
			}

			if err := config.LoadEnvFiles(files, overrides); err != nil {
				t.Fatalf("LoadEnvFiles: %v", err)
			}

			if got := os.Getenv(envFileVar); got != test.want {
				t.Errorf("%s = %q, want %q", envFileVar, got, test.want)
			}
		})
	}
}
