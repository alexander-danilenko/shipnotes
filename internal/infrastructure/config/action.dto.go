package config

import (
	"fmt"
	"strings"

	"gopkg.in/yaml.v3"
)

// Action is one routing action. In YAML it is either a bare word (`skip`,
// `break`) or a one-entry map (`add_group: Fixes`, `tag: breaking`,
// `fail: "not in this release"`).
type Action struct {
	Kind   ActionKind
	Group  string // set only for ActionAddGroup
	Tag    string // set only for ActionTag
	Reason string // set only for ActionFail
}

// UnmarshalYAML reads the bare-word, `add_group:`, `tag:` and `fail:` forms of
// an action.
func (a *Action) UnmarshalYAML(node *yaml.Node) error {
	if node.Kind == yaml.ScalarNode {
		if kind := ActionKind(node.Value); kind == ActionSkip || kind == ActionBreak {
			a.Kind = kind

			return nil
		}

		return shapeError(node,
			fmt.Sprintf("unknown action %q (want skip, break, add_group: <name>, tag: <name> or fail: <reason>)",
				node.Value))
	}

	if node.Kind == yaml.MappingNode && len(node.Content) == 2 && node.Content[1].Kind == yaml.ScalarNode {
		value := strings.TrimSpace(node.Content[1].Value)

		switch ActionKind(node.Content[0].Value) {
		case ActionAddGroup:
			a.Kind, a.Group = ActionAddGroup, value

			return nil
		case ActionTag:
			a.Kind, a.Tag = ActionTag, value

			return nil
		case ActionFail:
			a.Kind, a.Reason = ActionFail, value

			return nil
		case ActionSkip, ActionBreak:
			// Bare words only; fall through to the shape error below.
		}
	}

	return shapeError(node, "an action must be skip, break, add_group: <name>, tag: <name> or fail: <reason>")
}
