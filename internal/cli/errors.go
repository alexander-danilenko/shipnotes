package cli

import (
	"errors"
	"strings"

	"github.com/alexander-danilenko/shipnotes/internal/infrastructure/config"
	"github.com/alexander-danilenko/shipnotes/internal/infrastructure/terminal"
	"github.com/alexander-danilenko/shipnotes/templates"
)

// printConfigError shows why the config could not be loaded. A missing config
// file points at `shipnotes init` (R26); validation problems are listed one
// per line, each naming its key and where the value came from (a file and
// line, an env var, or a flag).
func printConfigError(console *terminal.Console, err error) {
	if errors.Is(err, config.ErrNotFound) {
		console.Failure("💥 " + err.Error())
		console.Dim("Run 'shipnotes init <template>' to create .shipnotes.yml. Templates: " +
			strings.Join(templates.Names(), ", ") + ".")

		return
	}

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
