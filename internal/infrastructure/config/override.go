package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

// Op is how an override changes the current value of its key.
type Op string

// The override operations. Append and Prepend work only on list keys (R9).
const (
	OpReplace Op = "="
	OpAppend  Op = "+="
	OpPrepend Op = "^="
)

// Override is one value given for a config key from outside the config files:
// an env var or a `--<dotted.path>=<value>` flag.
type Override struct {
	Path   string // the dotted key path, such as `jira.filter.jql`
	Op     Op
	Value  string // the raw text, read by the key's kind when applied
	Source string // where it came from, such as `env SHIPNOTES_JIRA_TOKEN`; never holds the value, which may be a secret
}

// EnvOverrides returns the overrides set in the environment, read through
// lookup (os.LookupEnv in production). For each known key it reads
// SHIPNOTES_<KEY>, then SHIPNOTES_<KEY>__PREPEND, then SHIPNOTES_<KEY>__APPEND,
// in key order, so the result does not depend on the environment's order. A
// variable set to the empty string counts as set. Other SHIPNOTES_* variables
// are ignored, because the environment is shared with other tools.
func EnvOverrides(lookup func(string) (string, bool)) []Override {
	forms := []struct {
		suffix string
		op     Op
	}{{"", OpReplace}, {"__PREPEND", OpPrepend}, {"__APPEND", OpAppend}}

	var overrides []Override

	for _, path := range slices.Sorted(maps.Keys(configKeys())) {
		for _, form := range forms {
			name := envName(path) + form.suffix
			if value, ok := lookup(name); ok {
				overrides = append(overrides, Override{Path: path, Op: form.op, Value: value, Source: "env " + name})
			}
		}
	}

	return overrides
}

// FlagOverride reads one command-line argument shaped
// `--<dotted.path>[+|^]=<value>`. It reports false for any other argument,
// such as `--format=json`, which is left for the cli's own flags. A dotted
// path that is not a config key is still an override, so that applying it
// reports the typo instead of the flag parser calling it unknown.
func FlagOverride(arg string) (Override, bool) {
	rest, isLong := strings.CutPrefix(arg, "--")
	name, value, hasValue := strings.Cut(rest, "=")

	if !isLong || !hasValue {
		return Override{}, false
	}

	op := OpReplace

	if path, ok := strings.CutSuffix(name, "+"); ok {
		name, op = path, OpAppend
	} else if path, ok := strings.CutSuffix(name, "^"); ok {
		name, op = path, OpPrepend
	}

	if _, known := configKeys()[name]; !known && !strings.Contains(name, ".") {
		return Override{}, false
	}

	return Override{Path: name, Op: op, Value: value, Source: "flag --" + name + string(op)}, true
}

// applyOverrides returns root with the overrides applied in the order given,
// so a later override beats an earlier one: pass the env overrides first, then
// the flags (R7). Every override that cannot be applied is reported, and the
// rest still apply. Each override is checked for unknown keys and wrong
// types on its own, so a problem names the env var or flag that caused it.
// root is not modified.
func applyOverrides(root *yaml.Node, overrides []Override) (*yaml.Node, []Problem) {
	keys := configKeys()

	var problems []Problem

	for _, override := range overrides {
		value, err := overrideValue(root, override, keys)
		if err != nil {
			problems = append(problems, Problem{Source: override.Source, Path: override.Path, Message: err.Error()})

			continue
		}

		tree := nestUnder(override.Path, value)

		if found := typeProblems(tree); len(found) > 0 {
			for _, problem := range found {
				// The line is in the override's own text, not in a file, and
				// yaml's message quotes the value, which may be a secret.
				problem.Source, problem.Line = override.Source, 0
				if !strings.HasPrefix(problem.Message, unknownKey) {
					problem.Message = "wrong type of value for this key"
				}

				if problem.Path == "" {
					problem.Path = override.Path
				}

				problems = append(problems, problem)
			}

			continue
		}

		root = mergeNodes(root, tree)
	}

	return root, problems
}

// overrideValue returns the new value for the override's key: its text read
// by the key's kind, and for append or prepend the current list extended.
func overrideValue(root *yaml.Node, override Override, keys map[string]keyKind) (*yaml.Node, error) {
	kind, known := keys[override.Path]

	switch {
	case !known:
		if replacement, removed := removedKeys[override.Path]; removed {
			return nil, errors.New("not a config key: it was removed; " + replacement)
		}

		return nil, errors.New("not a config key that can be overridden")
	case kind != kindArray && override.Op != OpReplace:
		return nil, fmt.Errorf("%s works only on a list key; use = to set this value", override.Op)
	case kind == kindString:
		return &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: override.Value}, nil
	case kind == kindScalar:
		return &yaml.Node{Kind: yaml.ScalarNode, Value: override.Value}, nil
	}

	list, err := parseJSONArray(override.Value)
	if err != nil || override.Op == OpReplace {
		return list, err
	}

	var current []*yaml.Node
	if node := nodeAt(root, override.Path); node != nil && node.Kind == yaml.SequenceNode {
		current = node.Content
	}

	if override.Op == OpAppend {
		list.Content = slices.Concat(current, list.Content)
	} else {
		list.Content = slices.Concat(list.Content, current)
	}

	return list, nil
}

// parseJSONArray reads text as a JSON array into a YAML node. JSON is valid
// YAML, so the yaml parser builds the node once json.Valid has confirmed the
// text is strict JSON.
func parseJSONArray(text string) (*yaml.Node, error) {
	var document yaml.Node

	if !json.Valid([]byte(text)) || yaml.Unmarshal([]byte(text), &document) != nil ||
		document.Content[0].Kind != yaml.SequenceNode {
		return nil, errors.New(`want a JSON array, such as ["a", "b"]`)
	}

	return document.Content[0], nil
}

// nestUnder wraps value in one map per key of the dotted path, so that
// `jira.filter.jql` and v become {jira: {filter: {jql: v}}}, ready to merge
// over the config tree.
func nestUnder(path string, value *yaml.Node) *yaml.Node {
	for _, name := range slices.Backward(strings.Split(path, ".")) {
		key := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: name}
		value = &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map", Content: []*yaml.Node{key, value}}
	}

	return value
}
