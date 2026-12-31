package config

import (
	"fmt"
	"regexp"

	"gopkg.in/yaml.v3"

	"github.com/alexander-danilenko/shipnotes/internal/domain/routing"
	"github.com/alexander-danilenko/shipnotes/internal/domain/routing/conditions"
)

// The combinator keys of a routing condition. Every other condition key is a
// leaf condition from the routing conditions registry.
const (
	combinatorAnd = "and"
	combinatorOr  = "or"
	combinatorNot = "not"
)

// The two keys of a routing rule that are not conditions.
const (
	keyActions = "actions"
	keyName    = "name"
)

// ruleNamePattern is the shape of a rule name. It cannot start with "routing[",
// so a name never collides with the id an unnamed rule gets.
var ruleNamePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]*$`)

// tagPattern is the shape of a tag name. The Markdown template writes a tag
// inside raw HTML (<kbd>), so a tag holds no character HTML would read.
var tagPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]*$`)

// rules checks every routing rule in the tree and stores each rule's built
// condition and id in config.Routing. It is the one place that reads a rule's
// condition tree: the shape check, the regexes, the Jira rule and the build
// happen in the same walk, so they cannot drift apart.
func (c *checker) rules(config Config) {
	// At gate 3 with Jira off, a ticket condition is a problem.
	c.ticketsOff = c.gate == GateOverrides && !config.Jira.Enabled

	sequence := nodeAt(c.root, "routing")

	// A routing value that is not a list is a type error decode already reported.
	if sequence == nil || sequence.Kind != yaml.SequenceNode || len(sequence.Content) != len(config.Routing) {
		return
	}

	// Each name taken so far, mapped to the path of the rule that took it.
	named := map[string]string{}

	for i, node := range sequence.Content {
		path := fmt.Sprintf("routing[%d]", i)
		config.Routing[i].When = c.rule(node, path, config.Routing[i].Actions)
		config.Routing[i].ID = c.ruleID(node, path, named)
	}
}

// ruleID checks one rule's optional `name` and returns the rule's id: the name
// when it is set and valid, otherwise path. A name must match ruleNamePattern
// and no earlier rule may use it; named records each name taken.
func (c *checker) ruleID(node *yaml.Node, path string, named map[string]string) string {
	if node.Kind != yaml.MappingNode {
		return path
	}

	at := mapValueIndex(node, keyName)
	if at < 0 {
		return path
	}

	key, value := node.Content[at-1], node.Content[at]
	namePath := joinPath(path, keyName)

	if value.Kind != yaml.ScalarNode || !ruleNamePattern.MatchString(value.Value) {
		c.addAt(key, namePath, "must match "+ruleNamePattern.String()+
			": lowercase letters, digits, _ and -, starting with a letter or digit")

		return path
	}

	if first, taken := named[value.Value]; taken {
		c.addAt(key, namePath, fmt.Sprintf("%q already names %s; each rule name must be unique", value.Value, first))

		return path
	}

	named[value.Value] = path

	return value.Value
}

// rule checks one routing rule, a map of the `actions` key and condition keys,
// and builds its conditions: every one must hold. The actions were decoded by
// Rule.UnmarshalYAML; this checks that there is at least one, that each
// add_group names a group, that each tag matches tagPattern and that each fail
// gives a reason.
//
//nolint:ireturn // reason: an empty rule is an empty routing.All, a broken one has no condition.
func (c *checker) rule(node *yaml.Node, path string, actions []routing.Action) routing.Condition {
	if node.Kind != yaml.MappingNode {
		c.addAt(node, path, "a routing rule must be a map of conditions and actions")

		return nil
	}

	when := c.conditionKeys(node, path, true)
	actionsPath := joinPath(path, keyActions)

	if len(actions) == 0 {
		c.add(actionsPath, "a routing rule needs at least one action", path)
	}

	for i, action := range actions {
		actionPath := fmt.Sprintf("%s[%d]", actionsPath, i)

		if action.Kind == routing.AddGroup && action.Group == "" {
			c.add(actionPath, "add_group needs a group name")
		}

		if action.Kind == routing.Fail && action.Reason == "" {
			c.add(actionPath, "fail needs a reason")
		}

		if action.Kind == routing.Tag && !tagPattern.MatchString(action.Tag) {
			c.add(actionPath, "tag must match "+tagPattern.String()+
				": lowercase letters, digits, _ and -, starting with a letter or digit")
		}
	}

	return when
}

// conditionMap checks and builds one condition map nested in a combinator,
// which must hold at least one condition.
func (c *checker) conditionMap(node *yaml.Node, path, combinator string) routing.All {
	if node.Kind != yaml.MappingNode || len(node.Content) == 0 {
		c.addAt(node, path, "`"+combinator+"` needs a map of at least one condition")

		return nil
	}

	return c.conditionKeys(node, path, false)
}

// conditionKeys checks and builds every condition key of a map. In a rule
// (isRule) the `actions` and `name` keys are skipped; in a map nested in
// and/or/not they are unknown condition keys like any other. A key written twice is reported: both conditions
// would have to hold at once, so a rule that means "either" would never match.
// yaml.v3 catches a repeated key only when it decodes into a struct or a map,
// and a rule is read from its raw node.
func (c *checker) conditionKeys(node *yaml.Node, path string, isRule bool) routing.All {
	all := routing.All{}
	firstLine := map[string]int{}

	for i := 0; i+1 < len(node.Content); i += 2 {
		key, value := node.Content[i], node.Content[i+1]
		keyPath := joinPath(path, key.Value)

		if line, seen := firstLine[key.Value]; seen {
			message := fmt.Sprintf("already set at line %d", line)
			if key.Value != keyActions && key.Value != keyName {
				message += "; write several conditions with `or`"
			}

			c.addAt(key, keyPath, message)

			continue
		}

		firstLine[key.Value] = key.Line

		if isRule && (key.Value == keyActions || key.Value == keyName) {
			continue
		}

		if condition := c.condition(key, value, keyPath); condition != nil {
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
func (c *checker) condition(key, value *yaml.Node, path string) routing.Condition {
	switch key.Value {
	case combinatorAnd, combinatorOr:
		if value.Kind != yaml.SequenceNode || len(value.Content) == 0 {
			c.addAt(key, path, "`"+key.Value+"` needs a non-empty list of conditions")

			return nil
		}

		groups := make([]routing.Condition, 0, len(value.Content))
		for i, item := range value.Content {
			groups = append(groups, c.conditionMap(item, fmt.Sprintf("%s[%d]", path, i), key.Value))
		}

		if key.Value == combinatorAnd {
			return routing.All(groups)
		}

		return routing.Any(groups)
	case combinatorNot:
		return routing.Not{Of: c.conditionMap(value, path, combinatorNot)}
	}

	return c.leaf(key, value, path)
}

// leaf checks and builds one registered condition from its definition: the
// value must have the kind the definition names, and a ticket condition needs
// Jira.
//
//nolint:ireturn // reason: each registry entry builds its own concrete condition type.
func (c *checker) leaf(key, value *yaml.Node, path string) routing.Condition {
	definition, ok := conditions.Lookup(key.Value)
	if !ok {
		c.addAt(key, path, unknownKeyMessage(path))

		return nil
	}

	if definition.NeedsJira && c.ticketsOff {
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

		re, err := compileRegex(value.Value)
		if err != nil {
			c.addAt(key, path, err.Error())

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
