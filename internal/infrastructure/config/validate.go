package config

import (
	"errors"
	"fmt"
	"net/mail"
	"net/url"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/alexander-danilenko/shipnotes/internal/domain/routing"
	"github.com/alexander-danilenko/shipnotes/internal/domain/routing/conditions"
	"github.com/alexander-danilenko/shipnotes/internal/infrastructure/markdown"
)

// Gate is one of the three points where the config is validated (R10–R12).
// Each gate checks a later, more complete version of the config, so a problem
// is reported at the earliest place it could come from.
type Gate int

// The three validation gates, in the order they run.
const (
	// GatePrimary checks .shipnotes.yml on its own.
	GatePrimary Gate = iota + 1
	// GateFileSystem checks .shipnotes.yml with .shipnotes.local.yml merged over it.
	GateFileSystem
	// GateOverrides checks the final config, after env and flag overrides, and
	// is the only gate that requires values to be present.
	GateOverrides
)

func (g Gate) String() string {
	names := map[Gate]string{GatePrimary: "primary", GateFileSystem: "file system", GateOverrides: "overrides"}

	return fmt.Sprintf("gate %d (%s)", int(g), names[g])
}

// Problem is one thing wrong with the config. Path is the dotted key path,
// such as `routing[3].subject`. Source says where the value came
// from: a config file (with Line set), `env SHIPNOTES_…`, or `flag --…`.
type Problem struct {
	Gate    Gate
	Path    string
	Source  string
	Line    int
	Message string
}

func (p Problem) String() string {
	var parts []string

	switch {
	case p.Source != "" && p.Line > 0:
		parts = append(parts, p.Source+" line "+strconv.Itoa(p.Line))
	case p.Source != "":
		parts = append(parts, p.Source)
	case p.Line > 0:
		parts = append(parts, "line "+strconv.Itoa(p.Line))
	}

	if p.Path != "" {
		parts = append(parts, p.Path)
	}

	return strings.Join(append(parts, p.Message), ": ")
}

// ValidationError lists every problem found at one gate. Validation stops at
// the first gate that finds any, and reports all of that gate's problems at
// once so the user can fix them in one pass.
type ValidationError struct {
	Gate     Gate
	Problems []Problem
}

func (e *ValidationError) Error() string {
	parts := make([]string, 0, len(e.Problems))
	for _, problem := range e.Problems {
		parts = append(parts, problem.String())
	}

	return "config " + e.Gate.String() + " failed: " + strings.Join(parts, "; ")
}

// AsValidationError unwraps err into a *ValidationError when possible, so the
// caller can print the problems one per line.
func AsValidationError(err error) (*ValidationError, bool) {
	return errors.AsType[*ValidationError](err)
}

// failGate returns a *ValidationError for gate when there are problems, with
// the gate stamped on each one, and nil otherwise.
func failGate(gate Gate, problems []Problem) error {
	if len(problems) == 0 {
		return nil
	}

	for i := range problems {
		problems[i].Gate = gate
	}

	return &ValidationError{Gate: gate, Problems: problems}
}

// Finalize applies the overrides (env first, then flags) to the files'
// merged config and runs gate 3: every rule of gates 1 and 2 again, plus the
// values a run requires, which are checked only here because they usually come
// from the local file or the environment. A value that is wholly $NAME or
// ${NAME} is replaced by that environment variable first. The returned Config
// is ready to use.
func Finalize(files Files, overrides []Override) (Config, error) {
	final, problems := applyOverrides(files.Merged, overrides)

	check := newChecker(GateOverrides, final, sources{files: files.documents(), overrides: overrides})

	// The tree's nodes are the files' own, so this expands them in place; the
	// files are not read again after this, the last step of loading.
	for _, ref := range expandEnvRefs(final, "") {
		check.add(ref.path, "refers to $"+ref.name+", which is not set in the environment or an env file")
	}

	config := check.run()
	problems = append(problems, check.problems...)

	return config, failGate(GateOverrides, problems)
}

// documents returns the config files that were read, main file first.
func (f Files) documents() []*Document {
	if f.Local == nil {
		return []*Document{f.Main}
	}

	return []*Document{f.Main, f.Local}
}

// validateTree decodes one config tree and checks it with the rules every gate
// shares (KTD4). Each problem names where its value came from.
func validateTree(gate Gate, root *yaml.Node, from sources) (Config, []Problem) {
	check := newChecker(gate, root, from)
	config := check.run()

	return config, check.problems
}

// newChecker returns a checker for one gate's tree.
func newChecker(gate Gate, root *yaml.Node, from sources) *checker {
	return &checker{gate: gate, root: root, from: from, owners: from.owners()}
}

// run decodes the tree and applies the rules every gate shares; at
// GateOverrides it adds the checks for values a run requires.
func (c *checker) run() Config {
	config, err := decode(c.root)
	if err != nil {
		// Each file and each override is decoded on its own before this, so
		// this only reports a mismatch those earlier checks could not see.
		c.problems = append(c.problems, decodeProblems(err)...)
	}

	c.patterns(config)
	c.actions(config)
	c.preprocessors(config)
	c.markdownTemplate(config.Markdown.Template)

	if c.gate == GateOverrides {
		c.required(config)
	}

	return config
}

// checker collects the problems of one tree, each with its source.
type checker struct {
	gate     Gate
	root     *yaml.Node
	from     sources
	owners   map[*yaml.Node]*Document
	problems []Problem
}

// add records a problem at path. Its source is the first of path and the
// fallback paths that has one, so a missing value can point at the key that
// made it required.
func (c *checker) add(path, message string, fallbacks ...string) {
	problem := Problem{Path: path, Message: message}

	for _, candidate := range append([]string{path}, fallbacks...) {
		if source, line, ok := c.sourceOf(candidate); ok {
			problem.Source, problem.Line = source, line

			break
		}
	}

	c.problems = append(c.problems, problem)
}

// sourceOf says where the value at path came from: the file that holds its
// node, or else the last override that set it or a key above it.
func (c *checker) sourceOf(path string) (source string, line int, ok bool) {
	if node := nodeAt(c.root, path); node != nil {
		if document, found := c.owners[node]; found {
			return document.Path, node.Line, true
		}
	}

	for _, override := range c.from.overrides {
		if override.Path == path || strings.HasPrefix(path, override.Path+".") ||
			strings.HasPrefix(path, override.Path+"[") {
			source, ok = override.Source, true // keep looking: a later override wins
		}
	}

	return source, 0, ok
}

// patterns checks that every regex literal compiles (KTD13). An empty pattern
// is rejected too: it matches every commit, which is never what a condition
// means.
func (c *checker) patterns(config Config) {
	for i, rule := range config.Routing {
		walkConditions(fmt.Sprintf("routing[%d]", i), rule.When, func(path string, condition Condition) {
			if definition, ok := conditions.Lookup(condition.Key); ok && definition.Value == conditions.Regex {
				c.pattern(path, condition.Regex)
			}
		})
	}

	if literal := config.Jira.CommitSubjectRegex; literal != "" {
		c.pattern("jira.commit_subject_regex", literal)
	}

	if literal := config.Jira.CommitBodyRegex; literal != "" {
		c.pattern("jira.commit_body_regex", literal)
	}
}

// walkConditions calls visit with the path of every leaf condition in a
// condition map, however deeply it sits inside and, or and not.
func walkConditions(path string, all Conditions, visit func(path string, condition Condition)) {
	for _, condition := range all {
		conditionPath := path + "." + condition.Key

		switch condition.Key {
		case CombinatorAnd, CombinatorOr:
			for i, group := range condition.Groups {
				walkConditions(fmt.Sprintf("%s[%d]", conditionPath, i), group, visit)
			}
		case CombinatorNot:
			for _, group := range condition.Groups {
				walkConditions(conditionPath, group, visit)
			}
		default:
			visit(conditionPath, condition)
		}
	}
}

// pattern checks one regex literal.
func (c *checker) pattern(path, literal string) {
	if _, err := routing.ParseRegex(literal); err != nil {
		c.add(path, err.Error())

		return
	}

	if strings.HasPrefix(literal, "//") {
		c.add(path, fmt.Sprintf("regex %q has an empty pattern, which matches everything", literal))
	}
}

// markdownTemplate checks that markdown.template parses. A file problem points
// at the template's own line in the file: block-scalar text (`template: |`)
// starts on the line after the key.
func (c *checker) markdownTemplate(text string) {
	const path = "markdown.template"

	if text == "" {
		return
	}

	_, err := markdown.ParseTemplate(text)
	if err == nil {
		return
	}

	c.add(path, err.Error())

	var templateErr *markdown.TemplateError
	if !errors.As(err, &templateErr) {
		return
	}

	// add found the key's line; move it to the template's own line.
	problem := &c.problems[len(c.problems)-1]

	node := nodeAt(c.root, path)
	if problem.Line > 0 && node != nil && node.Style&(yaml.LiteralStyle|yaml.FoldedStyle) != 0 {
		problem.Line = node.Line + templateErr.Line
	}
}

// actions checks that every routing rule does something. The action words
// themselves are checked when the YAML is decoded.
func (c *checker) actions(config Config) {
	for i, rule := range config.Routing {
		path := fmt.Sprintf("routing[%d].actions", i)

		if len(rule.Actions) == 0 {
			c.add(path, "a routing rule needs at least one action", fmt.Sprintf("routing[%d]", i))
		}

		for j, action := range rule.Actions {
			if action.Kind == ActionAddGroup && action.Group == "" {
				c.add(fmt.Sprintf("%s[%d]", path, j), "add_group needs a group name")
			}
		}
	}
}

// required runs the gate-3 checks: the values a run needs, and the rules that
// depend on jira.enabled, which is often set only in the local file or env.
func (c *checker) required(config Config) {
	jira := config.Jira

	if !jira.Enabled {
		c.jiraOff(config)

		return
	}

	if parsed, err := url.Parse(jira.BaseURL); err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") ||
		parsed.Host == "" {
		c.add("jira.base_url", "required when jira.enabled is true: an http(s) URL such as https://acme.atlassian.net",
			"jira.enabled")
	}

	if jira.CommitSubjectRegex == "" {
		c.add("jira.commit_subject_regex", "required when jira.enabled is true", "jira.enabled")
	}

	if jira.Email == "" {
		c.add("jira.email", "required when jira.enabled is true", "jira.enabled")
	} else if address, err := mail.ParseAddress(jira.Email); err != nil || address.Address != jira.Email {
		c.add("jira.email", "must be a single email address", "jira.enabled")
	}

	if jira.Token == "" {
		c.add("jira.token", "required when jira.enabled is true", "jira.enabled")
	}
}

// jiraOff reports what needs Jira while it is off: the ticket conditions and
// the jira_markdown_links preprocessor.
func (c *checker) jiraOff(config Config) {
	for i, rule := range config.Routing {
		walkConditions(fmt.Sprintf("routing[%d]", i), rule.When, func(path string, condition Condition) {
			if definition, ok := conditions.Lookup(condition.Key); ok && definition.NeedsJira {
				c.add(path, "ticket conditions need Jira; set jira.enabled to true or remove the condition",
					"jira.enabled")
			}
		})
	}

	for i, preprocessor := range config.Preprocessors {
		if preprocessor == PreprocessorJiraLinks {
			c.add(fmt.Sprintf("preprocessors[%d]", i),
				"jira_markdown_links needs Jira; set jira.enabled to true or remove it", "jira.enabled")
		}
	}
}

// preprocessors checks that every listed preprocessor exists.
func (c *checker) preprocessors(config Config) {
	for i, preprocessor := range config.Preprocessors {
		if preprocessor != PreprocessorGithubLinks && preprocessor != PreprocessorJiraLinks {
			c.add(fmt.Sprintf("preprocessors[%d]", i), fmt.Sprintf(
				"unknown preprocessor %q (want %s or %s)", preprocessor, PreprocessorGithubLinks, PreprocessorJiraLinks))
		}
	}
}

// sources is what a gate's tree was built from: the config files it merges
// and the overrides applied over them.
type sources struct {
	files     []*Document
	overrides []Override
}

// owners maps every node of the config files to the file it was read from.
// Merging shares nodes rather than copying them, so a node in a merged tree
// still names its file.
func (s sources) owners() map[*yaml.Node]*Document {
	owners := make(map[*yaml.Node]*Document)

	var walk func(node *yaml.Node, document *Document)

	walk = func(node *yaml.Node, document *Document) {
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
