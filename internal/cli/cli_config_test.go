package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// templateVar overrides markdown.template. With -o - the template is the whole
// of stdout, so the tests below read there which config layer won.
const templateVar = "SHIPNOTES_MARKDOWN_TEMPLATE"

// configCommands are the two commands that load the config, as the arguments
// that follow --repo-dir.
func configCommands() map[string][]string {
	return map[string][]string{
		"run":    {"-o", "-"},
		"render": {"render", goldenPath("multi_group.json.golden"), "-o", "-"},
	}
}

// writeConfigFiles writes files into repoDir and unsets each variable in vars,
// now and again when the test ends: loading an env file writes to the process
// environment.
func writeConfigFiles(t *testing.T, repoDir string, files map[string]string, vars ...string) {
	t.Helper()

	for name, content := range files {
		if err := os.WriteFile(filepath.Join(repoDir, name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	for _, name := range vars {
		t.Setenv(name, "") // restores the variable when the test ends
		_ = os.Unsetenv(name)
	}
}

// A flag wins over a real environment variable, which wins over an env file,
// and env_files can itself be overridden.
func TestConfigPrecedence(t *testing.T) {
	const flagTemplate = "--markdown.template=from the flag"

	tests := []struct {
		name  string
		env   map[string]string
		flags []string
		want  string
	}{
		{name: "an env file sets a config key", want: "from .env"},
		{
			name: "a real variable wins over an env file",
			env:  map[string]string{templateVar: "from the environment"},
			want: "from the environment",
		},
		{
			name:  "a flag wins over a real variable",
			env:   map[string]string{templateVar: "from the environment"},
			flags: []string{flagTemplate},
			want:  "from the flag",
		},
		{name: "a flag wins over an env file", flags: []string{flagTemplate}, want: "from the flag"},
		{name: "a flag changes env_files", flags: []string{`--env_files=["ci.env"]`}, want: "from ci.env"},
		{
			name: "a real variable changes env_files",
			env:  map[string]string{"SHIPNOTES_ENV_FILES": `["ci.env"]`},
			want: "from ci.env",
		},
		{
			name:  "an env_files flag wins over the variable",
			env:   map[string]string{"SHIPNOTES_ENV_FILES": `["missing.env"]`},
			flags: []string{`--env_files=["ci.env"]`},
			want:  "from ci.env",
		},
	}

	for command, args := range configCommands() {
		repoDir := releaseRepo(t)

		for _, test := range tests {
			t.Run(command+"/"+test.name, func(t *testing.T) {
				writeConfigFiles(t, repoDir, map[string]string{
					".env":   templateVar + "=from .env\n",
					"ci.env": templateVar + "=from ci.env\n",
				}, templateVar)

				for name, value := range test.env {
					t.Setenv(name, value)
				}

				code, stdout, stderr := runStreams(append(append(args, "--repo-dir", repoDir), test.flags...)...)
				if code != 0 {
					t.Fatalf("exit code = %d; stderr:\n%s", code, stderr)
				}

				if got := strings.TrimSpace(stdout); got != test.want {
					t.Errorf("stdout = %q, want %q", got, test.want)
				}
			})
		}
	}
}

// A plain jira.token in the committed file is warned about, also when loading
// then fails, and no message holds the token.
func TestCommittedTokenWarning(t *testing.T) {
	const (
		token    = "s3cret-token"
		tokenVar = "SHIPNOTES_TEST_JIRA_TOKEN"
		warning  = "⚠️  "
		problem  = "Configuration validation failed at gate 3"
	)

	tests := []struct {
		name        string
		config      string
		wantCode    int
		wantWarning bool
	}{
		{name: "plain token", config: "jira:\n  token: " + token + "\n", wantWarning: true},
		{name: "reference to a variable", config: "jira:\n  token: ${" + tokenVar + "}\n"},
		{
			name:        "plain token and a config that fails gate 3",
			config:      "jira:\n  enabled: true\n  token: " + token + "\n",
			wantCode:    exitError,
			wantWarning: true,
		},
	}

	for command, args := range configCommands() {
		repoDir := releaseRepo(t)

		for _, test := range tests {
			t.Run(command+"/"+test.name, func(t *testing.T) {
				writeConfigFiles(t, repoDir, map[string]string{
					".shipnotes.yml": test.config,
					".env":           tokenVar + "=" + token + "\n",
				}, tokenVar)

				code, stdout, stderr := runStreams(append(args, "--repo-dir", repoDir)...)
				if code != test.wantCode {
					t.Fatalf("exit code = %d, want %d; stderr:\n%s", code, test.wantCode, stderr)
				}

				warnedAt := strings.Index(stderr, warning+filepath.Join(repoDir, ".shipnotes.yml")+": jira.token is a plain value")
				if (warnedAt >= 0) != test.wantWarning {
					t.Errorf("warned = %v, want %v; stderr:\n%s", warnedAt >= 0, test.wantWarning, stderr)
				}

				if failedAt := strings.Index(stderr, problem); test.wantCode != 0 && failedAt < warnedAt {
					t.Errorf("want the warning, then the failure; stderr:\n%s", stderr)
				}

				if strings.Contains(stdout+stderr, token) {
					t.Errorf("the output holds the token:\n%s\n%s", stdout, stderr)
				}
			})
		}
	}
}
