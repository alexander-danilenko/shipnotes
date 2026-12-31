package config

import (
	"os"
	"slices"

	"github.com/alexander-danilenko/shipnotes/internal/domain/report"
)

// Load returns the complete, validated config of the project in dir: the
// config files over the embedded default (gates 1 and 2), then the variables
// of the env files, then the env overrides and the flag overrides (gate 3).
// The flags come last, so a flag wins (R7).
//
// Loading writes the env files' variables to the process environment (KTD10).
//
// The notices are messages to show the user, in order. They are returned with
// an error too, so a warning that came before the error is not lost. No notice
// holds a config value, because the value may be the Jira token.
func Load(dir string, flags []Override) (Config, []report.Notice, error) {
	files, err := loadFiles(dir)
	if err != nil {
		return Config{}, nil, err
	}

	var notices []report.Notice

	if files.Main == nil {
		notices = append(notices, report.Notice{
			Severity: report.Note,
			Text:     "No .shipnotes.yml found; using an empty config. Run 'shipnotes init <template>' to group commits.",
		})
	}

	// Before finalize, which replaces a ${NAME} token with its value in the
	// tree that the check reads.
	if warning, ok := committedTokenWarning(files.Main); ok {
		notices = append(notices, report.Notice{Severity: report.Warning, Text: warning})
	}

	// env_files itself may be overridden, so the overrides are read twice:
	// once to find the env files, and again with the variables they set.
	if err := loadConfiguredEnvFiles(files, slices.Concat(envOverrides(os.LookupEnv), flags)); err != nil {
		return Config{}, notices, err
	}

	config, err := finalize(files, slices.Concat(envOverrides(os.LookupEnv), flags))

	return config, notices, err
}
