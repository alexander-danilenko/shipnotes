package config

import (
	"reflect"
	"strings"
)

// envPrefix starts the name of every env var that overrides a config key.
const envPrefix = "SHIPNOTES_"

// keyKind says how the text of an override is read for a config key (R8).
type keyKind int

const (
	// kindString keeps the text exactly as given, so `1234567` stays a string.
	kindString keyKind = iota
	// kindScalar lets YAML read the text as its natural type (true, 12); a value
	// of the wrong type is a decode error, as it would be in the file.
	kindScalar
	// kindArray reads the text as a JSON array.
	kindArray
)

// configKeys maps every config key that can be overridden, as a dotted path
// such as `jira.filter.jql`, to its kind. It is built by reflecting over the
// yaml tags of Config, so a new config field can be overridden without being
// listed anywhere. A list is one key: an override replaces or extends the
// whole list, never one item of it.
func configKeys() map[string]keyKind {
	keys := make(map[string]keyKind)
	addConfigKeys(reflect.TypeFor[Config](), "", keys)

	return keys
}

// addConfigKeys adds the keys of struct type t, under path, to keys.
func addConfigKeys(t reflect.Type, path string, keys map[string]keyKind) {
	for name, fieldType := range yamlFields(t) {
		keyPath := joinPath(path, name)

		// Every other kind (bool, numbers) is a plain YAML scalar.
		//exhaustive:ignore
		switch fieldType.Kind() {
		case reflect.Struct:
			addConfigKeys(fieldType, keyPath, keys)
		case reflect.Slice:
			keys[keyPath] = kindArray
		case reflect.String:
			keys[keyPath] = kindString
		default:
			keys[keyPath] = kindScalar
		}
	}
}

// envName returns the env var that overrides the key at path (R6):
// `jira.commit_subject_regex` becomes `SHIPNOTES_JIRA_COMMIT_SUBJECT_REGEX`.
// Env names are looked up from the known keys, never split back into a path,
// because an underscore inside a key would make the split ambiguous.
func envName(path string) string {
	return envPrefix + strings.ToUpper(strings.ReplaceAll(path, ".", "_"))
}
