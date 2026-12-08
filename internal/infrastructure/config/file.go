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

	"gopkg.in/yaml.v3"

	"github.com/alexander-danilenko/shipnotes/internal/domain/routing/conditions"
)

// Config file base names. Each may be spelled .yml or .yaml, but not both.
const (
	mainConfigBase  = ".shipnotes"
	localConfigBase = ".shipnotes.local"
)

// ErrNotFound reports that the project directory has no .shipnotes.yml (or
// .yaml). The cli turns it into a hint to run `shipnotes init`.
var ErrNotFound = errors.New("no .shipnotes.yml config file found")

// Document is one parsed config file: its path and its top-level YAML map. The
// nodes keep their line numbers, so later checks can point at the exact line.
type Document struct {
	Path string
	Root *yaml.Node
}

// Files is the config as read from disk, before any env or flag override.
type Files struct {
	Main   *Document  // .shipnotes.yml, always present
	Local  *Document  // .shipnotes.local.yml, nil when the file does not exist
	Merged *yaml.Node // Main with Local merged over it (see mergeNodes)
	Config Config     // Merged, decoded into typed structs
}

// LoadFiles reads .shipnotes.yml from dir, and .shipnotes.local.yml when it
// exists, and runs the first two validation gates: gate 1 checks the main file
// on its own, and gate 2 checks the local file merged over it. A problem
// names the file and line it is in. A missing main file is ErrNotFound.
func LoadFiles(dir string) (Files, error) {
	mainPath, err := findConfigFile(dir, mainConfigBase)
	if err != nil {
		return Files{}, err
	}

	if mainPath == "" {
		return Files{}, fmt.Errorf("%w in %s", ErrNotFound, dir)
	}

	localPath, err := findConfigFile(dir, localConfigBase)
	if err != nil {
		return Files{}, err
	}

	mainDoc, err := readDocument(mainPath, GatePrimary)
	if err != nil {
		return Files{}, err
	}

	files := Files{Main: mainDoc, Merged: mainDoc.Root}

	config, problems := validateTree(GatePrimary, files.Merged, sources{files: files.documents()})
	if err := failGate(GatePrimary, problems); err != nil {
		return Files{}, err
	}

	if localPath != "" {
		files.Local, err = readDocument(localPath, GateFileSystem)
		if err != nil {
			return Files{}, err
		}

		files.Merged = mergeNodes(mainDoc.Root, files.Local.Root)

		config, problems = validateTree(GateFileSystem, files.Merged, sources{files: files.documents()})
		if err := failGate(GateFileSystem, problems); err != nil {
			return Files{}, err
		}
	}

	files.Config = config

	return files, nil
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
		// that would hide the main config behind ErrNotFound, or silently drop
		// the local file's overrides.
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

// readDocument parses one config file and checks its keys and value types.
// Its problems fail the given gate: the gate that first reads this file.
func readDocument(path string, gate Gate) (*Document, error) {
	data, err := os.ReadFile(path) //nolint:gosec // G304: a fixed config file name inside the project directory.
	if err != nil {
		return nil, fmt.Errorf("could not read config file: %w", err)
	}

	var document yaml.Node
	if err := yaml.Unmarshal(data, &document); err != nil {
		return nil, failGate(gate, []Problem{{Source: path, Message: err.Error()}})
	}

	root := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"} // an empty file is an empty config
	if len(document.Content) > 0 {
		root = document.Content[0]
	}

	if root.Kind != yaml.MappingNode {
		return nil, failGate(gate, []Problem{
			{Source: path, Line: root.Line, Message: "the config must be a YAML map of keys"},
		})
	}

	problems := typeProblems(root)
	for i := range problems {
		problems[i].Source = path
	}

	if err := failGate(gate, problems); err != nil {
		return nil, err
	}

	return &Document{Path: path, Root: root}, nil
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

// decode turns a config tree into typed structs, starting from the defaults.
func decode(root *yaml.Node) (Config, error) {
	config := Config{Jira: Jira{CommitSubjectRegex: DefaultCommitSubjectRegex}}
	err := root.Decode(&config)

	return config, err
}

// decodeProblems splits a yaml decode error into one problem per message,
// moving each message's leading "line N:" into Problem.Line.
func decodeProblems(err error) []Problem {
	var typeErr *yaml.TypeError
	if !errors.As(err, &typeErr) {
		return []Problem{{Message: err.Error()}}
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

		problems = append(problems, problem)
	}

	return problems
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
// (Rule, Action, Project); checkKeys leaves their insides to them, except for
// Rule, whose condition tree it walks itself.
var unmarshalerType = reflect.TypeFor[yaml.Unmarshaler]()

// checkKeys records every map key in node that the Go type t has no yaml tag
// for. yaml.v3's own KnownFields check names only the bare key and its Go type,
// not the dotted path (`routing[0].or[1].subjet`) a user can search for,
// so the check walks the node tree itself.
//
// shortcut: YAML anchors and `<<` merge keys are not followed, so a `<<` key is
// reported as unknown; support them if a real config needs them.
func checkKeys(node *yaml.Node, t reflect.Type, path string, problems *[]Problem) {
	if t == reflect.TypeFor[Rule]() {
		checkRule(node, path, problems)

		return
	}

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

// checkRule reports the shape problems of one routing rule: a rule must be a
// map of the `actions` key and condition keys.
func checkRule(node *yaml.Node, path string, problems *[]Problem) {
	if node.Kind != yaml.MappingNode {
		*problems = append(*problems, Problem{
			Line: node.Line, Path: path, Message: "a routing rule must be a map of conditions and actions",
		})

		return
	}

	checkRepeatedKeys(node, path, problems)

	for i := 0; i+1 < len(node.Content); i += 2 {
		if key := node.Content[i]; key.Value != keyActions {
			checkCondition(key, node.Content[i+1], joinPath(path, key.Value), problems)
		}
	}
}

// checkConditions reports the shape problems of one condition map, which must
// hold at least one condition.
func checkConditions(node *yaml.Node, path, combinator string, problems *[]Problem) {
	if node.Kind != yaml.MappingNode || len(node.Content) == 0 {
		*problems = append(*problems, Problem{
			Line: node.Line, Path: path, Message: "`" + combinator + "` needs a map of at least one condition",
		})

		return
	}

	checkRepeatedKeys(node, path, problems)

	for i := 0; i+1 < len(node.Content); i += 2 {
		key := node.Content[i]
		checkCondition(key, node.Content[i+1], joinPath(path, key.Value), problems)
	}
}

// checkRepeatedKeys reports a key written twice in one map. Both conditions
// would have to hold at once, so a rule that means "either" would never match.
// yaml.v3 catches this only when it decodes into a struct or a map, and a rule
// is read from its raw node.
func checkRepeatedKeys(node *yaml.Node, path string, problems *[]Problem) {
	firstLine := map[string]int{}

	for i := 0; i+1 < len(node.Content); i += 2 {
		key := node.Content[i]

		line, seen := firstLine[key.Value]
		if !seen {
			firstLine[key.Value] = key.Line

			continue
		}

		message := fmt.Sprintf("already set at line %d", line)
		if key.Value != keyActions {
			message += "; write several conditions with `or`"
		}

		*problems = append(*problems, Problem{Line: key.Line, Path: joinPath(path, key.Value), Message: message})
	}
}

// checkCondition reports the shape problems of one condition key and its
// value: an unknown key, an and/or that is not a non-empty list, or a value of
// the wrong kind for a registered condition.
func checkCondition(key, value *yaml.Node, path string, problems *[]Problem) {
	report := func(message string) {
		*problems = append(*problems, Problem{Line: key.Line, Path: path, Message: message})
	}

	switch key.Value {
	case CombinatorAnd, CombinatorOr:
		if value.Kind != yaml.SequenceNode || len(value.Content) == 0 {
			report("`" + key.Value + "` needs a non-empty list of conditions")

			return
		}

		for i, item := range value.Content {
			checkConditions(item, fmt.Sprintf("%s[%d]", path, i), key.Value, problems)
		}

		return
	case CombinatorNot:
		checkConditions(value, path, CombinatorNot, problems)

		return
	}

	definition, ok := conditions.Lookup(key.Value)

	switch {
	case !ok:
		report(unknownKeyMessage(path))
	case definition.Value == conditions.Regex && value.Kind != yaml.ScalarNode:
		report("takes one regex such as /^fix/i; write several with `or`")
	case definition.Value == conditions.Bool && (value.Kind != yaml.ScalarNode || value.Tag != "!!bool"):
		report("takes true or false")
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
