package config

import (
	"slices"

	"gopkg.in/yaml.v3"
)

// mergeNodes returns base with over laid on top, the rule for putting
// .shipnotes.local.yml over .shipnotes.yml: maps merge key by key, and any
// other value in over (a scalar, an array, or null) replaces base's value whole.
// Arrays replace rather than concatenate because routing rule order matters, and a
// concatenated list would leave no way to remove or reorder an item. A null over
// a map is the exception: a section key left with every child commented out
// (`markdown:` alone) reads as null, and it sets no keys rather than wiping the
// defaults below it.
//
// Neither input is modified. The result shares the untouched nodes, which keep
// their original line numbers.
func mergeNodes(base, over *yaml.Node) *yaml.Node {
	if base.Kind == yaml.MappingNode && over.Kind == yaml.ScalarNode && over.Tag == "!!null" {
		return base
	}

	if base.Kind != yaml.MappingNode || over.Kind != yaml.MappingNode {
		return over
	}

	merged := *base
	merged.Content = slices.Clone(base.Content)

	for i := 0; i+1 < len(over.Content); i += 2 {
		key, value := over.Content[i], over.Content[i+1]

		if at := mapValueIndex(&merged, key.Value); at >= 0 {
			merged.Content[at] = mergeNodes(merged.Content[at], value)
		} else {
			merged.Content = append(merged.Content, key, value)
		}
	}

	return &merged
}

// mapValueIndex returns the index in mapping.Content of the value stored under
// key, or -1 when the map has no such key. A YAML map node lists its keys and
// values alternately: key, value, key, value.
func mapValueIndex(mapping *yaml.Node, key string) int {
	for i := 0; i+1 < len(mapping.Content); i += 2 {
		if mapping.Content[i].Value == key {
			return i + 1
		}
	}

	return -1
}
