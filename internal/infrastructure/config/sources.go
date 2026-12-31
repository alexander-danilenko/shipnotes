package config

import (
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// sources is what a gate's tree was built from: the config files it merges
// and the overrides applied over them.
type sources struct {
	files     []*configDocument
	overrides []Override
}

// owners maps every node of the config files to the file it was read from.
// Merging shares nodes rather than copying them, so a node in a merged tree
// still names its file.
func (s sources) owners() map[*yaml.Node]*configDocument {
	owners := make(map[*yaml.Node]*configDocument)

	var walk func(node *yaml.Node, document *configDocument)

	walk = func(node *yaml.Node, document *configDocument) {
		owners[node] = document
		for _, child := range node.Content {
			walk(child, document)
		}
	}

	for _, document := range s.files {
		walk(document.Root, document)
	}

	return owners
}

// nodeAt returns the node at a key path such as `routing[3].or[0].subject`,
// or nil when the path is not in the tree. Each part may end in one [index].
func nodeAt(node *yaml.Node, path string) *yaml.Node {
	for part := range strings.SplitSeq(path, ".") {
		name, index, hasIndex := strings.Cut(part, "[")

		if node == nil || node.Kind != yaml.MappingNode {
			return nil
		}

		at := mapValueIndex(node, name)
		if at < 0 {
			return nil
		}

		node = node.Content[at]

		if hasIndex {
			i, err := strconv.Atoi(strings.TrimSuffix(index, "]"))
			if err != nil || node.Kind != yaml.SequenceNode || i < 0 || i >= len(node.Content) {
				return nil
			}

			node = node.Content[i]
		}
	}

	return node
}
