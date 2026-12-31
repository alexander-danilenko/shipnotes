package config

import (
	"fmt"
	"strings"

	"github.com/alexander-danilenko/shipnotes/internal/domain/routing"
	"gopkg.in/yaml.v3"
)

// Rule is one routing rule: conditions that must all hold, and the actions to
// apply when they do. Rules run in config order. In YAML it is one map: the
// `actions` key, the optional `name` key, and any number of condition keys.
//
// It holds the complete domain rule and adds only the YAML form, because the
// domain does not import yaml. Decoding fills Name and Actions. The gate
// checker's rule walk (rule_walk.go) then sets ID and When, and reports every
// problem in the rule.
type Rule struct {
	routing.Rule
}

// UnmarshalYAML reads a rule map's actions and name. The condition keys are
// left to the rule walk, which knows each key's full path and source.
func (r *Rule) UnmarshalYAML(node *yaml.Node) error {
	if node.Kind != yaml.MappingNode {
		return nil
	}

	if at := mapValueIndex(node, keyName); at >= 0 && node.Content[at].Kind == yaml.ScalarNode {
		r.Name = node.Content[at].Value
	}

	if at := mapValueIndex(node, keyActions); at >= 0 {
		var actions []Action
		if err := node.Content[at].Decode(&actions); err != nil {
			return err
		}

		for _, decoded := range actions {
			r.Actions = append(r.Actions, decoded.Action)
		}
	}

	return nil
}

// Action reads the YAML form of a routing.Action, which is either a bare word
// (`skip`, `break`) or a one-entry map (`add_group: Fixes`, `tag: breaking`,
// `fail: "not in this release"`).
type Action struct {
	routing.Action
}

// UnmarshalYAML reads the bare-word, `add_group:`, `tag:` and `fail:` forms of
// an action.
func (a *Action) UnmarshalYAML(node *yaml.Node) error {
	if node.Kind == yaml.ScalarNode {
		if kind := routing.ActionKind(node.Value); kind == routing.Skip || kind == routing.Break {
			a.Kind = kind

			return nil
		}

		return shapeError(node,
			fmt.Sprintf("unknown action %q (want skip, break, add_group: <name>, tag: <name> or fail: <reason>)",
				node.Value))
	}

	if node.Kind == yaml.MappingNode && len(node.Content) == 2 && node.Content[1].Kind == yaml.ScalarNode {
		value := strings.TrimSpace(node.Content[1].Value)

		switch routing.ActionKind(node.Content[0].Value) {
		case routing.AddGroup:
			a.Kind, a.Group = routing.AddGroup, value

			return nil
		case routing.Tag:
			a.Kind, a.Tag = routing.Tag, value

			return nil
		case routing.Fail:
			a.Kind, a.Reason = routing.Fail, value

			return nil
		case routing.Skip, routing.Break:
			// Bare words only; fall through to the shape error below.
		}
	}

	return shapeError(node, "an action must be skip, break, add_group: <name>, tag: <name> or fail: <reason>")
}
