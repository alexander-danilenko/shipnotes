package config

import (
	"gopkg.in/yaml.v3"

	"github.com/alexander-danilenko/shipnotes/internal/domain/routing"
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
