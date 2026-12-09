package config

import (
	"fmt"
)

// Gate is one of the three points where the config is validated (R10–R12).
// Each gate checks a later, more complete version of the config, so a problem
// is reported at the earliest place it could come from.
type Gate int

// The three validation gates, in the order they run.
const (
	// GatePrimary checks .shipnotes.yml on its own.
	GatePrimary Gate = iota + 1
	// GateFileSystem checks .shipnotes.yml with .shipnotes.local.yml merged over it.
	GateFileSystem
	// GateOverrides checks the final config, after env and flag overrides, and
	// is the only gate that requires values to be present.
	GateOverrides
)

func (g Gate) String() string {
	names := map[Gate]string{GatePrimary: "primary", GateFileSystem: "file system", GateOverrides: "overrides"}

	return fmt.Sprintf("gate %d (%s)", int(g), names[g])
}
