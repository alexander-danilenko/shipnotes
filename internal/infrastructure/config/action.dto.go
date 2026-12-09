package config

import (
	"fmt"
	"strings"

	"gopkg.in/yaml.v3"
)

// Action is one routing action. In YAML it is either a bare word (`skip`,
// `break`) or a one-entry map (`add_group: Fixes`).
type Action struct {
	Kind  ActionKind
	Group string // set only for ActionAddGroup
}

// UnmarshalYAML reads the bare-word and `add_group:` forms of an action.
func (a *Action) UnmarshalYAML(node *yaml.Node) error {
	if node.Kind == yaml.ScalarNode {
		if kind := ActionKind(node.Value); kind == ActionSkip || kind == ActionBreak {
			a.Kind = kind

			return nil
		}

		return shapeError(node, fmt.Sprintf("unknown action %q (want skip, break, or add_group: <name>)", node.Value))
	}

	if node.Kind == yaml.MappingNode && len(node.Content) == 2 &&
		node.Content[0].Value == string(ActionAddGroup) && node.Content[1].Kind == yaml.ScalarNode {
		a.Kind = ActionAddGroup
		a.Group = strings.TrimSpace(node.Content[1].Value)

		return nil
	}

	return shapeError(node, "an action must be skip, break, or add_group: <name>")
}
