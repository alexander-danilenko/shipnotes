package config

import (
	"gopkg.in/yaml.v3"
)

// Files is the config layers below the overrides: the embedded default and
// the files read from disk, before any env or flag override.
type Files struct {
	Dir     string     // the project directory the config files are looked for in
	Default *Document  // the embedded default config, always present
	Main    *Document  // .shipnotes.yml, nil when the file does not exist
	Local   *Document  // .shipnotes.local.yml, nil when the file does not exist
	Merged  *yaml.Node // Default, then Main, then Local, merged (see mergeNodes)
	Config  Config     // Merged, decoded into typed structs
}

// documents returns the config layers that were read, lowest first.
func (f Files) documents() []*Document {
	documents := []*Document{f.Default}

	for _, document := range []*Document{f.Main, f.Local} {
		if document != nil {
			documents = append(documents, document)
		}
	}

	return documents
}
