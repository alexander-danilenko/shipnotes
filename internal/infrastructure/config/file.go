package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"

	"github.com/alexander-danilenko/shipnotes/templates"
	"gopkg.in/yaml.v3"
)

// Config file base names. Each may be spelled .yml or .yaml, but not both.
const (
	mainConfigBase  = ".shipnotes"
	localConfigBase = ".shipnotes.local"
)

// configFiles is the config layers below the overrides: the embedded default and
// the files read from disk, before any env or flag override.
type configFiles struct {
	Dir     string          // the project directory the config files are looked for in
	Default *configDocument // the embedded default config, always present
	Main    *configDocument // .shipnotes.yml, nil when the file does not exist
	Local   *configDocument // .shipnotes.local.yml, nil when the file does not exist
	Merged  *yaml.Node      // Default, then Main, then Local, merged (see mergeNodes)
	Config  Config          // Merged, decoded into typed structs
}

// documents returns the config layers that were read, lowest first.
func (f configFiles) documents() []*configDocument {
	documents := []*configDocument{f.Default}

	for _, document := range []*configDocument{f.Main, f.Local} {
		if document != nil {
			documents = append(documents, document)
		}
	}

	return documents
}

// configDocument is one parsed config layer: its path (DefaultSource for the
// embedded default) and its top-level YAML map. The nodes keep their line
// numbers, so later checks can point at the exact line.
type configDocument struct {
	Path string
	Root *yaml.Node
}

// loadFiles reads the config layers below the overrides and runs the first
// two validation gates. The embedded default config is always the lowest
// layer; .shipnotes.yml from dir is merged over it when it exists, and
// .shipnotes.local.yml over both. Gate 1 checks the default with the main
// file; gate 2 checks the local file merged over them. A problem names the
// file and line it is in. A missing main file is not an error: the default
// applies alone, and configFiles.Main is nil.
func loadFiles(dir string) (configFiles, error) {
	mainPath, err := findConfigFile(dir, mainConfigBase)
	if err != nil {
		return configFiles{}, err
	}

	localPath, err := findConfigFile(dir, localConfigBase)
	if err != nil {
		return configFiles{}, err
	}

	files := configFiles{Dir: dir, Default: defaultDocument()}
	files.Merged = files.Default.Root

	if mainPath != "" {
		files.Main, err = readDocument(mainPath, GatePrimary)
		if err != nil {
			return configFiles{}, err
		}

		files.Merged = mergeNodes(files.Merged, files.Main.Root)
	}

	config, problems := validateTree(GatePrimary, files.Merged, sources{files: files.documents()})
	if err := failGate(GatePrimary, problems); err != nil {
		return configFiles{}, err
	}

	if localPath != "" {
		files.Local, err = readDocument(localPath, GateFileSystem)
		if err != nil {
			return configFiles{}, err
		}

		files.Merged = mergeNodes(files.Merged, files.Local.Root)

		config, problems = validateTree(GateFileSystem, files.Merged, sources{files: files.documents()})
		if err := failGate(GateFileSystem, problems); err != nil {
			return configFiles{}, err
		}
	}

	files.Config = config

	return files, nil
}

// defaultDocument parses the embedded default config. It is part of the
// binary, so a default that is missing or does not parse is a build-time bug,
// not a user error: it panics.
func defaultDocument() *configDocument {
	text, ok := templates.Get(templates.DefaultName)
	if !ok {
		panic("the embedded default config " + templates.DefaultFile + " is missing")
	}

	document, err := parseDocument(DefaultSource, []byte(text), GatePrimary)
	if err != nil {
		panic("the embedded default config " + templates.DefaultFile + " is broken: " + err.Error())
	}

	return document
}

// findConfigFile returns the path of base+".yml" or base+".yaml" in dir, or ""
// when neither exists. Both existing is an error: picking one silently would
// hide the other from the user.
func findConfigFile(dir, base string) (string, error) {
	var found []string

	for _, ext := range []string{".yml", ".yaml"} {
		candidate := filepath.Join(dir, base+ext)

		info, err := os.Stat(candidate)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}

		// Any other error (such as no permission) must not read as "no file":
		// that would silently run on the default alone, or drop the local
		// file's overrides.
		if err != nil {
			return "", fmt.Errorf("could not check config file: %w", err)
		}

		if !info.IsDir() {
			found = append(found, candidate)
		}
	}

	switch len(found) {
	case 0:
		return "", nil
	case 1:
		return found[0], nil
	default:
		return "", fmt.Errorf("both %s and %s exist; keep only one", found[0], found[1])
	}
}

// readDocument reads and parses one config file; see parseDocument.
func readDocument(path string, gate Gate) (*configDocument, error) {
	data, err := os.ReadFile(path) //nolint:gosec // G304: a fixed config file name inside the project directory.
	if err != nil {
		return nil, fmt.Errorf("could not read config file: %w", err)
	}

	return parseDocument(path, data, gate)
}

// parseDocument parses one config layer and checks its keys and value types.
// source names the layer in problems: a file path, or DefaultSource. Its
// problems fail the given gate: the gate that first reads this layer.
func parseDocument(source string, data []byte, gate Gate) (*configDocument, error) {
	var document yaml.Node
	if err := yaml.Unmarshal(data, &document); err != nil {
		return nil, failGate(gate, []Problem{{Source: source, Message: hideValue(err.Error())}})
	}

	root := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"} // an empty file is an empty config
	if len(document.Content) > 0 {
		root = document.Content[0]
	}

	if root.Kind != yaml.MappingNode {
		return nil, failGate(gate, []Problem{
			{Source: source, Line: root.Line, Message: "the config must be a YAML map of keys"},
		})
	}

	problems := typeProblems(root)
	for i := range problems {
		problems[i].Source = source
	}

	if err := failGate(gate, problems); err != nil {
		return nil, err
	}

	return &configDocument{Path: source, Root: root}, nil
}

// typeProblems returns the unknown keys and wrongly typed values in a config
// tree, without a source: the caller knows where the tree came from.
func typeProblems(root *yaml.Node) []Problem {
	var problems []Problem

	checkKeys(root, reflect.TypeFor[Config](), "", &problems)

	if _, err := decode(root); err != nil {
		problems = append(problems, decodeProblems(err)...)
	}

	return problems
}

// decode turns a config tree into typed structs. Every default comes from the
// default config layer in the tree, none from Go.
func decode(root *yaml.Node) (Config, error) {
	var config Config

	err := root.Decode(&config)

	return config, err
}

// decodeProblems splits a yaml decode error into one problem per message,
// moving each message's leading "line N:" into Problem.Line and hiding the
// config value that a message quotes.
func decodeProblems(err error) []Problem {
	var typeErr *yaml.TypeError
	if !errors.As(err, &typeErr) {
		return []Problem{{Message: hideValue(err.Error())}}
	}

	problems := make([]Problem, 0, len(typeErr.Errors))

	for _, message := range typeErr.Errors {
		problem := Problem{Message: message}

		if rest, ok := strings.CutPrefix(message, "line "); ok {
			number, text, _ := strings.Cut(rest, ": ")
			if line, err := strconv.Atoi(number); err == nil {
				problem.Line, problem.Message = line, text
			}
		}

		problem.Message = hideValue(problem.Message)
		problems = append(problems, problem)
	}

	return problems
}

// wrongType is the problem message for a value its key cannot hold.
const wrongType = "wrong type of value for this key"

// hideValue rewrites the yaml.v3 messages that quote text from the config: a
// value, a tag, an anchor name or a duplicate key, which can be inside a value.
// Any of them may be a secret under the wrong key. It keeps the expected type or
// the line, which comes last in a message. Every other message passes unchanged:
// yaml.v3's syntax errors are fixed texts.
func hideValue(message string) string {
	switch {
	case strings.HasPrefix(message, "cannot unmarshal "), strings.HasPrefix(message, "yaml: cannot decode "):
		return wrongType + ": want " + message[strings.LastIndex(message, " ")+1:]
	case strings.HasPrefix(message, "mapping key "):
		return "this key is already defined at line " + message[strings.LastIndex(message, " ")+1:]
	case strings.HasPrefix(message, "yaml: unknown anchor "):
		return "yaml: unknown anchor referenced; put a value that starts with * in quotes"
	case strings.HasPrefix(message, "yaml: anchor "):
		return "yaml: the value of an anchor contains itself"
	default:
		return message
	}
}

// unknownKey is the problem message for a key the config does not have.
const unknownKey = "unknown key"

// removedKeys points a key that older configs used at what replaced it.
var removedKeys = map[string]string{
	"jira.filter.group":         "route those commits with a `ticket_filter_match: false` routing rule instead",
	"git.commit_parsers":        "write the rules under the top-level `routing:` key instead",
	"github.replace_pr_links":   "list `github_markdown_links` under the top-level `preprocessors:` key instead",
	"github.replace_hash_links": "list `github_markdown_links` under the top-level `preprocessors:` key instead",
	"jira.replace_ticket_link":  "list `jira_markdown_links` under the top-level `preprocessors:` key instead",
}

// unknownKeyMessage is the problem message for an unknown key, with a pointer
// to the replacement when the key was removed.
func unknownKeyMessage(keyPath string) string {
	if replacement, ok := removedKeys[keyPath]; ok {
		return unknownKey + ": it was removed; " + replacement
	}

	return unknownKey
}

// isUnknownKey reports whether a problem message is an unknown-key message,
// with or without a removed key's pointer.
func isUnknownKey(message string) bool {
	return strings.HasPrefix(message, unknownKey)
}

// unmarshalerType is the interface of types that read their own YAML shape
// (Rule, Action, Project); checkKeys leaves their insides to them. A rule's
// condition keys are checked by the gate checker's rule walk (rule_walk.go).
var unmarshalerType = reflect.TypeFor[yaml.Unmarshaler]()

// checkKeys records every map key in node that the Go type t has no yaml tag
// for. yaml.v3's own KnownFields check names only the bare key and its Go type,
// not the dotted path (`routing[0].or[1].subjet`) a user can search for,
// so the check walks the node tree itself.
//
// shortcut: YAML anchors and `<<` merge keys are not followed, so a `<<` key is
// reported as unknown; support them if a real config needs them.
func checkKeys(node *yaml.Node, t reflect.Type, path string, problems *[]Problem) {
	if reflect.PointerTo(t).Implements(unmarshalerType) {
		return
	}

	switch {
	case t.Kind() == reflect.Struct && node.Kind == yaml.MappingNode:
		fields := yamlFields(t)

		for i := 0; i+1 < len(node.Content); i += 2 {
			key, value := node.Content[i], node.Content[i+1]
			keyPath := joinPath(path, key.Value)

			fieldType, ok := fields[key.Value]
			if !ok {
				*problems = append(*problems, Problem{Line: key.Line, Path: keyPath, Message: unknownKeyMessage(keyPath)})

				continue
			}

			checkKeys(value, fieldType, keyPath, problems)
		}
	case t.Kind() == reflect.Slice && node.Kind == yaml.SequenceNode:
		for i, item := range node.Content {
			checkKeys(item, t.Elem(), fmt.Sprintf("%s[%d]", path, i), problems)
		}
	default:
		// A scalar, or a value of the wrong shape: decode reports the type error.
	}
}

// yamlFields maps each yaml key name of struct type t to its field type.
func yamlFields(t reflect.Type) map[string]reflect.Type {
	fields := make(map[string]reflect.Type, t.NumField())

	for field := range t.Fields() {
		name, _, _ := strings.Cut(field.Tag.Get("yaml"), ",")
		if name != "" && name != "-" {
			fields[name] = field.Type
		}
	}

	return fields
}

// joinPath appends key to a dotted path.
func joinPath(path, key string) string {
	if path == "" {
		return key
	}

	return path + "." + key
}
