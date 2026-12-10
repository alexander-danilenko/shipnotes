package config

import (
	"gopkg.in/yaml.v3"
)

// Document is one parsed config layer: its path (DefaultSource for the
// embedded default) and its top-level YAML map. The nodes keep their line
// numbers, so later checks can point at the exact line.
type Document struct {
	Path string
	Root *yaml.Node
}
