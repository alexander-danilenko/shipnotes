package config

import (
	"fmt"

	"gopkg.in/yaml.v3"
)

// shapeError reports a value of the wrong shape at node's line. It returns a
// *yaml.TypeError rather than a plain error because yaml.v3 stops decoding at a
// plain error, but collects type errors and keeps going, so the user sees every
// problem in the file at once.
func shapeError(node *yaml.Node, message string) error {
	return &yaml.TypeError{Errors: []string{fmt.Sprintf("line %d: %s", node.Line, message)}}
}
