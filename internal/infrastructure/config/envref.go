package config

import (
	"os"
	"regexp"
	"strconv"

	"gopkg.in/yaml.v3"
)

// envRef matches a value that is wholly a reference to an environment
// variable, $NAME or ${NAME}. Only a whole value is a reference, so a regex or
// a JQL query that merely contains a "$" is left alone.
var envRef = regexp.MustCompile(`^\$(?:\{([A-Za-z_][A-Za-z0-9_]*)\}|([A-Za-z_][A-Za-z0-9_]*))$`)

// envRefName returns the variable a value refers to, and false when the value
// is not a reference.
func envRefName(value string) (string, bool) {
	match := envRef.FindStringSubmatch(value)
	if match == nil {
		return "", false
	}

	return match[1] + match[2], true
}

// expandEnvRefs replaces, in place, every scalar under node that is a
// reference ($NAME or ${NAME}) with that environment variable's value. It runs
// after the env files are loaded, so a reference can name any variable they
// set, such as a token the project's .env already keeps under its own name.
// It returns each reference whose variable is not set, in document order.
func expandEnvRefs(node *yaml.Node, path string) []unsetRef {
	var unset []unsetRef

	switch node.Kind {
	case yaml.MappingNode:
		for i := 0; i+1 < len(node.Content); i += 2 {
			unset = append(unset, expandEnvRefs(node.Content[i+1], joinPath(path, node.Content[i].Value))...)
		}
	case yaml.SequenceNode:
		for i, item := range node.Content {
			unset = append(unset, expandEnvRefs(item, path+"["+strconv.Itoa(i)+"]")...)
		}
	case yaml.ScalarNode:
		name, ok := envRefName(node.Value)
		if !ok {
			break
		}

		value, set := os.LookupEnv(name)
		if !set {
			unset = append(unset, unsetRef{path: path, name: name})

			break
		}

		node.Value = value
	case yaml.DocumentNode, yaml.AliasNode:
		// The tree is already unwrapped from its document, and an alias points
		// at a node that is expanded where it is defined.
	}

	return unset
}

// unsetRef is a config value that refers to an environment variable that is
// not set: path is the dotted key path, name the variable.
type unsetRef struct {
	path, name string
}
