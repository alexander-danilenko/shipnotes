package config

import (
	"gopkg.in/yaml.v3"
)

// Files is the config as read from disk, before any env or flag override.
type Files struct {
	Main   *Document  // .shipnotes.yml, always present
	Local  *Document  // .shipnotes.local.yml, nil when the file does not exist
	Merged *yaml.Node // Main with Local merged over it (see mergeNodes)
	Config Config     // Merged, decoded into typed structs
}

// documents returns the config files that were read, main file first.
func (f Files) documents() []*Document {
	if f.Local == nil {
		return []*Document{f.Main}
	}

	return []*Document{f.Main, f.Local}
}
