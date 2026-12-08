package config

import (
	"fmt"

	"gopkg.in/yaml.v3"

	"github.com/alexander-danilenko/shipnotes/internal/domain/routing"
	"github.com/alexander-danilenko/shipnotes/internal/domain/routing/conditions"
)

// The combinator keys of a routing condition. Every other condition key is a
// leaf condition from the routing conditions registry.
const (
	CombinatorAnd = "and"
	CombinatorOr  = "or"
	CombinatorNot = "not"
)

// keyActions is the one key of a routing rule that is not a condition.
const keyActions = "actions"

// rules checks every routing rule in the tree and stores each rule's built
// condition in config.Routing. It is the one place that reads a rule's
// condition tree: the shape check, the regexes, the Jira rule and the build
// happen in the same walk, so they cannot drift apart. ticketsOff is true at
// gate 3 when jira.enabled is false, where a ticket condition is a problem.
func (c *checker) rules(config Config, ticketsOff bool) {
	sequence := nodeAt(c.root, "routing")

	// A routing value that is not a list is a type error decode already reported.
	if sequence == nil || sequence.Kind != yaml.SequenceNode || len(sequence.Content) != len(config.Routing) {
		return
	}

	for i, node := range sequence.Content {
		config.Routing[i].When = c.rule(node, fmt.Sprintf("routing[%d]", i), config.Routing[i].Actions, ticketsOff)
	}
}

// rule checks one routing rule, a map of the `actions` key and condition keys,
// and builds its conditions: every one must hold. The actions were decoded by
// Action.UnmarshalYAML; this checks that there is at least one and that each
// add_group names a group.
//
//nolint:ireturn // reason: an empty rule is an empty routing.All, a broken one has no condition.
func (c *checker) rule(node *yaml.Node, path string, actions []Action, ticketsOff bool) routing.Condition {
	if node.Kind != yaml.MappingNode {
		c.addAt(node, path, "a routing rule must be a map of conditions and actions")

		return nil
	}

	when := c.conditionKeys(node, path, ticketsOff)

	if len(actions) == 0 {
		c.add(path+"."+keyActions, "a routing rule needs at least one action", path)
	}

	for i, action := range actions {
		if action.Kind == ActionAddGroup && action.Group == "" {
			c.add(fmt.Sprintf("%s.%s[%d]", path, keyActions, i), "add_group needs a group name")
		}
	}

	return when
}

// conditionMap checks and builds one condition map nested in a combinator,
// which must hold at least one condition.
func (c *checker) conditionMap(node *yaml.Node, path, combinator string, ticketsOff bool) routing.All {
	if node.Kind != yaml.MappingNode || len(node.Content) == 0 {
		c.addAt(node, path, "`"+combinator+"` needs a map of at least one condition")

		return nil
	}

	return c.conditionKeys(node, path, ticketsOff)
}

// conditionKeys checks and builds every condition key of a map, skipping the
// `actions` key of a rule. A key written twice is reported: both conditions
// would have to hold at once, so a rule that means "either" would never match.
// yaml.v3 catches a repeated key only when it decodes into a struct or a map,
// and a rule is read from its raw node.
func (c *checker) conditionKeys(node *yaml.Node, path string, ticketsOff bool) routing.All {
	all := routing.All{}
	firstLine := map[string]int{}

	for i := 0; i+1 < len(node.Content); i += 2 {
		key, value := node.Content[i], node.Content[i+1]
		keyPath := joinPath(path, key.Value)

		if line, seen := firstLine[key.Value]; seen {
			message := fmt.Sprintf("already set at line %d", line)
			if key.Value != keyActions {
				message += "; write several conditions with `or`"
			}

			c.addAt(key, keyPath, message)

			continue
		}

		firstLine[key.Value] = key.Line

		if key.Value == keyActions {
			continue
		}

		if condition := c.condition(key, value, keyPath, ticketsOff); condition != nil {
			all = append(all, condition)
		}
	}

	return all
}

// condition checks and builds one condition key and its value. The
// combinators nest condition maps; every other key comes from the conditions
// registry, so a new condition needs no change here. A problem is reported at
// the key's line, and the condition is nil.
//
//nolint:ireturn // reason: a condition is any of the combinators or a registry entry's own type.
func (c *checker) condition(key, value *yaml.Node, path string, ticketsOff bool) routing.Condition {
	switch key.Value {
	case CombinatorAnd, CombinatorOr:
		if value.Kind != yaml.SequenceNode || len(value.Content) == 0 {
			c.addAt(key, path, "`"+key.Value+"` needs a non-empty list of conditions")

			return nil
		}

		groups := make([]routing.Condition, 0, len(value.Content))
		for i, item := range value.Content {
			groups = append(groups, c.conditionMap(item, fmt.Sprintf("%s[%d]", path, i), key.Value, ticketsOff))
		}

		if key.Value == CombinatorAnd {
			return routing.All(groups)
		}

		return routing.Any(groups)
	case CombinatorNot:
		return routing.Not{Of: c.conditionMap(value, path, CombinatorNot, ticketsOff)}
	}

	return c.leaf(key, value, path, ticketsOff)
}

// leaf checks and builds one registered condition from its definition: the
// value must have the kind the definition names, and a ticket condition needs
// Jira.
//
//nolint:ireturn // reason: each registry entry builds its own concrete condition type.
func (c *checker) leaf(key, value *yaml.Node, path string, ticketsOff bool) routing.Condition {
	definition, ok := conditions.Lookup(key.Value)
	if !ok {
		c.addAt(key, path, unknownKeyMessage(path))

		return nil
	}

	if definition.NeedsJira && ticketsOff {
		c.addAt(key, path, "ticket conditions need Jira; set jira.enabled to true or remove the condition",
			"jira.enabled")

		return nil
	}

	switch definition.Value {
	case conditions.Regex:
		if value.Kind != yaml.ScalarNode {
			c.addAt(key, path, "takes one regex such as /^fix/i; write several with `or`")

			return nil
		}

		re, problem := compileRegex(value.Value)
		if problem != "" {
			c.addAt(key, path, problem)

			return nil
		}

		return definition.Regex(re)
	case conditions.Bool:
		var want bool
		if value.Kind != yaml.ScalarNode || value.Tag != "!!bool" || value.Decode(&want) != nil {
			c.addAt(key, path, "takes true or false")

			return nil
		}

		return definition.Bool(want)
	}

	return nil
}
