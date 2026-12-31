package config

import (
	"gopkg.in/yaml.v3"
)

// failGate returns a *ValidationError for gate when there are problems, with
// the gate stamped on each one, and nil otherwise.
func failGate(gate Gate, problems []Problem) error {
	if len(problems) == 0 {
		return nil
	}

	for i := range problems {
		problems[i].Gate = gate
	}

	return &ValidationError{Gate: gate, Problems: problems}
}

// finalize applies the overrides (env first, then flags) to the files'
// merged config and runs gate 3: every rule of gates 1 and 2 again, plus the
// values a run requires, which are checked only here because they usually come
// from the local file or the environment. A value that is wholly $NAME or
// ${NAME} is replaced by that environment variable first. The returned Config
// is ready to use.
func finalize(files configFiles, overrides []Override) (Config, error) {
	final, problems := applyOverrides(files.Merged, overrides)

	check := newChecker(GateOverrides, final, sources{files: files.documents(), overrides: overrides})

	// The tree's nodes are the files' own, so this expands them in place; the
	// files are not read again after this, the last step of loading.
	for _, ref := range expandEnvRefs(final, "") {
		check.add(ref.path, "refers to $"+ref.name+", which is not set in the environment or an env file")
	}

	config := check.run()
	problems = append(problems, check.problems...)

	return config, failGate(GateOverrides, problems)
}

// validateTree decodes one config tree and checks it with the rules every gate
// shares (KTD4). Each problem names where its value came from.
func validateTree(gate Gate, root *yaml.Node, from sources) (Config, []Problem) {
	check := newChecker(gate, root, from)
	config := check.run()

	return config, check.problems
}
