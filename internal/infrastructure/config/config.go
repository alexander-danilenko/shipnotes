// Package config loads and validates the shipnotes configuration. It is an
// infrastructure adapter: it reads .shipnotes.yml and .shipnotes.local.yml,
// applies env-var and flag overrides, runs the three validation gates, and
// produces a Config the cli turns into the run's settings.
//
// The flow is LoadFiles (gates 1 and 2), then LoadEnvFiles, then Finalize with
// EnvOverrides and the flag overrides (gate 3). Each gate reports every problem
// at once, so the user can fix them in a single pass.
package config

import "path/filepath"

// LoadEnvFiles copies the variables of every file in env_files into the
// process environment, so EnvOverrides sees them as if they were real
// environment variables. The list is read from the config files with
// overrides applied, so SHIPNOTES_ENV_FILES and --env_files= can change it.
//
// The first value loaded for a variable wins, so list the most specific file
// first, and a real environment variable wins over every file. A relative path
// is relative to the main config file's folder; `~/` is the home folder. With
// no env_files set, the list is `.env`. A
// missing file is skipped, so a list can name optional files; a file that
// exists but cannot be read is an error. Call it once, before EnvOverrides.
func LoadEnvFiles(files Files, overrides []Override) error {
	// A bad override is reported by Finalize at gate 3, with its source.
	root, _ := applyOverrides(files.Merged, overrides)

	paths := []string{".env"} // the default when nothing sets env_files
	if node := nodeAt(root, "env_files"); node != nil {
		// Gates 1 and 2 and applyOverrides already rejected a wrong-typed
		// env_files, so this decode cannot fail.
		paths = nil
		_ = node.Decode(&paths)
	}

	return loadEnvFiles(filepath.Dir(files.Main.Path), paths)
}
