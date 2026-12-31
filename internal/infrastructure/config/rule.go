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
type Rule struct {
	// Name is the rule's optional name, "" when unset. The rule walk checks
	// its shape and that no other rule uses it.
	Name string
	// ID names the rule in the output: Name when set, otherwise its place in
	// the list, "routing[<0-based index>]". The rule walk sets it.
	ID string
	// When is the rule's conditions, built by the gate checker's rule walk
	// (rule_walk.go), which also reports every problem in them. Decoding leaves it nil.
	When    routing.Condition
	Actions []Action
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
		return node.Content[at].Decode(&r.Actions)
	}

	return nil
}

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

// ActionKind names what a routing action does.
type ActionKind string

// The routing actions. AddGroup carries a group name, Tag a tag name and Fail
// a reason; Skip and Break are bare words.
const (
	ActionAddGroup ActionKind = "add_group"
	ActionSkip     ActionKind = "skip"
	ActionBreak    ActionKind = "break"
	ActionTag      ActionKind = "tag"
	ActionFail     ActionKind = "fail"
)
