package cli

import (
	"github.com/alexander-danilenko/shipnotes/internal/infrastructure/config"
	"github.com/alexander-danilenko/shipnotes/internal/infrastructure/terminal"
)

// printConfigError shows why the config could not be loaded. Validation
// problems are listed one per line, each naming its key and where the value
// came from (a file and line, the built-in default, an env var, or a flag).
func printConfigError(console *terminal.Console, err error) {
	validationErr, ok := config.AsValidationError(err)
	if !ok {
		console.Failure("💥 " + err.Error())

		return
	}

	console.Failure("\n💥 Configuration validation failed at " + validationErr.Gate.String())

	for _, problem := range validationErr.Problems {
		console.Warn("  • " + problem.String())
	}

	console.Dim("\nFix each key where its value comes from: the named config file, " +
		"the SHIPNOTES_* environment variable, or the --<key>= flag.")
}
