package config

import (
	"os"
	"path/filepath"
	"testing"
)

// envFileVar is the variable the env-file tests read. It is not a config key,
// so no other test or override sees it.
const envFileVar = "SHIPNOTES_TEST_ENV_FILE_VALUE"

// repoWithEnvFiles writes a config and the named env files (each setting
// envFileVar to its own name) into a temp repo root and loads the config.
func repoWithEnvFiles(t *testing.T, configBody string, envFiles ...string) configFiles {
	t.Helper()

	// loadConfiguredEnvFiles writes into the real environment via os.Setenv, which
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

	files, err := loadFiles(dir)
	if err != nil {
		t.Fatalf("loadFiles: %v", err)
	}

	return files
}

func TestLoadConfiguredEnvFiles(t *testing.T) {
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

			var overrides []Override

			for _, arg := range test.overrides {
				overrides = append(overrides, mustFlag(t, arg))
			}

			if err := loadConfiguredEnvFiles(files, overrides); err != nil {
				t.Fatalf("loadConfiguredEnvFiles: %v", err)
			}

			if got := os.Getenv(envFileVar); got != test.want {
				t.Errorf("%s = %q, want %q", envFileVar, got, test.want)
			}
		})
	}
}
