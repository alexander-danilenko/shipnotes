package config

import (
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"
)

// schemaPath is the published JSON Schema, relative to this package's folder
// (go test runs in the package folder).
const schemaPath = "../../../schema/shipnotes.schema.json"

// schemaNode is the part of a JSON Schema the sync test reads: an object's
// properties and an array's item schema. Value rules (types, regex shape) are
// not compared; Go has no standard-library JSON Schema validator, so those are
// kept in step by review (KTD14).
type schemaNode struct {
	Properties map[string]schemaNode `json:"properties"`
	Items      *schemaNode           `json:"items"`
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
	// (groups[], git.commit_parsers[]) on their own. Items with a custom YAML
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
