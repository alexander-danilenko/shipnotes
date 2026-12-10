package config

import (
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/alexander-danilenko/shipnotes/internal/domain/routing/conditions"
)

// schemaPath is the published JSON Schema, relative to this package's folder
// (go test runs in the package folder).
const schemaPath = "../../../schema/shipnotes.schema.json"

// schemaNode is the part of a JSON Schema the sync test reads: an object's
// properties, an array's item schema, and a key's default. Value rules (types,
// regex shape) are not compared; Go has no standard-library JSON Schema
// validator, so those are kept in step by review (KTD14).
type schemaNode struct {
	Properties map[string]schemaNode `json:"properties"`
	Items      *schemaNode           `json:"items"`
	Default    json.RawMessage       `json:"default"`
}

// TestSchema_MatchesConfigKeys fails when the schema and the Go config disagree
// on the set of config keys, in either direction (R28). Adding a config field
// without a schema entry, or the other way round, fails here.
func TestSchema_MatchesConfigKeys(t *testing.T) {
	root := readSchema(t)

	// The leaf keys, as the override registry lists them: a struct is walked
	// into, and a list is one key.
	schemaKeys := make(map[string]bool)
	addSchemaKeys(root, "", schemaKeys)

	goKeys := make(map[string]bool)
	for path := range configKeys() {
		goKeys[path] = true
	}

	compareKeys(t, "config keys", goKeys, schemaKeys)

	// The registry stops at lists, so compare the fields of list items
	// (groups[], routing[]) on their own. Items with a custom YAML
	// form (projects, actions) have no yaml tags and are skipped.
	for path, kind := range configKeys() {
		if kind != kindArray {
			continue
		}

		elem := fieldType(t, path).Elem()
		if elem.Kind() != reflect.Struct {
			continue // a list of plain values, such as env_files
		}

		goFields := yamlFields(elem)
		if len(goFields) == 0 {
			continue
		}

		item := schemaAt(root, path).Items
		if item == nil {
			t.Errorf("schema %s: has no items schema", path)

			continue
		}

		goNames := make(map[string]bool)
		for name := range goFields {
			goNames[name] = true
		}

		schemaNames := make(map[string]bool)
		for name := range item.Properties {
			schemaNames[name] = true
		}

		compareKeys(t, path+"[] fields", goNames, schemaNames)
	}
}

// TestSchema_DefaultsMatchDefaultConfig fails when a default the schema shows
// an editor differs from the value in templates/default.config_template.yml,
// the one source of defaults, or is missing there.
func TestSchema_DefaultsMatchDefaultConfig(t *testing.T) {
	checkSchemaDefaults(t, readSchema(t), "", defaultDocument().Root)
}

// checkSchemaDefaults compares the default of every property under node with
// the value at the same key path in the default config.
func checkSchemaDefaults(t *testing.T, node schemaNode, path string, defaults *yaml.Node) {
	t.Helper()

	for name, child := range node.Properties {
		keyPath := joinPath(path, name)
		checkSchemaDefaults(t, child, keyPath, defaults)

		if child.Default == nil {
			continue
		}

		var want any
		if err := json.Unmarshal(child.Default, &want); err != nil {
			t.Fatalf("schema %s: default: %v", keyPath, err)
		}

		value := nodeAt(defaults, keyPath)
		if value == nil {
			t.Errorf("schema %s: has default %s, but the default config does not set it", keyPath, child.Default)

			continue
		}

		var got any
		if err := value.Decode(&got); err != nil {
			t.Fatalf("default config %s: %v", keyPath, err)
		}

		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s: the schema's default is %v, the default config's %v", keyPath, want, got)
		}
	}
}

// readSchema parses the schema file.
func readSchema(t *testing.T) schemaNode {
	t.Helper()

	data, err := os.ReadFile(schemaPath)
	if err != nil {
		t.Fatalf("read schema: %v", err)
	}

	var root schemaNode
	if err := json.Unmarshal(data, &root); err != nil {
		t.Fatalf("parse schema: %v", err)
	}

	return root
}

// addSchemaKeys adds the leaf keys under node to keys: a property with
// properties of its own is an object and is walked into; any other property is
// a key.
func addSchemaKeys(node schemaNode, path string, keys map[string]bool) {
	for name, child := range node.Properties {
		keyPath := joinPath(path, name)
		if len(child.Properties) > 0 {
			addSchemaKeys(child, keyPath, keys)
		} else {
			keys[keyPath] = true
		}
	}
}

// schemaAt returns the schema of the property at a dotted path.
func schemaAt(root schemaNode, path string) schemaNode {
	node := root
	for name := range strings.SplitSeq(path, ".") {
		node = node.Properties[name]
	}

	return node
}

// fieldType returns the Go type of the config field at a dotted path.
func fieldType(t *testing.T, path string) reflect.Type {
	t.Helper()

	typ := reflect.TypeFor[Config]()
	for name := range strings.SplitSeq(path, ".") {
		next, ok := yamlFields(typ)[name]
		if !ok {
			t.Fatalf("no config field at %s", path)
		}

		typ = next
	}

	return typ
}

// compareKeys reports every key in one set but not the other.
func compareKeys(t *testing.T, what string, goKeys, schemaKeys map[string]bool) {
	t.Helper()

	for key := range goKeys {
		if !schemaKeys[key] {
			t.Errorf("%s: %q is in the Go config but not in %s", what, key, schemaPath)
		}
	}

	for key := range schemaKeys {
		if !goKeys[key] {
			t.Errorf("%s: %q is in %s but not in the Go config", what, key, schemaPath)
		}
	}
}

// conditionSchema is the part of a condition's schema the registry sync test
// reads: a regex condition refers to the regex definition, a bool condition
// has type boolean.
type conditionSchema struct {
	Ref  string `json:"$ref"`
	Type string `json:"type"`
}

// TestSchema_MatchesConditionRegistry fails when the schema's routing
// conditions and the conditions registry disagree on a key or its value type,
// in either direction. A new condition file therefore needs its schema entry.
func TestSchema_MatchesConditionRegistry(t *testing.T) {
	data, err := os.ReadFile(schemaPath)
	if err != nil {
		t.Fatalf("read schema: %v", err)
	}

	var schema struct {
		Defs struct {
			ConditionKeys struct {
				Properties map[string]conditionSchema `json:"properties"`
			} `json:"condition_keys"`
		} `json:"$defs"`
	}
	if err := json.Unmarshal(data, &schema); err != nil {
		t.Fatalf("parse schema: %v", err)
	}

	kinds := map[conditions.ValueKind]string{conditions.Regex: "regex", conditions.Bool: "bool"}

	goKinds := map[string]string{}
	for _, definition := range conditions.Registry {
		goKinds[definition.Key] = kinds[definition.Value]
	}

	schemaKinds := map[string]string{}

	for key, property := range schema.Defs.ConditionKeys.Properties {
		switch {
		case key == combinatorAnd || key == combinatorOr || key == combinatorNot:
			continue
		case property.Ref == "#/$defs/regex":
			schemaKinds[key] = "regex"
		case property.Type == "boolean":
			schemaKinds[key] = "bool"
		default:
			schemaKinds[key] = "neither a regex nor a boolean"
		}
	}

	for key, kind := range goKinds {
		if schemaKinds[key] != kind {
			t.Errorf("condition %q: the registry takes a %s, the schema has %q", key, kind, schemaKinds[key])
		}
	}

	for key := range schemaKinds {
		if _, ok := goKinds[key]; !ok {
			t.Errorf("condition %q is in %s but not in the conditions registry", key, schemaPath)
		}
	}
}
