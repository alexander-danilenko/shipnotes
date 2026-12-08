package config

import (
	"fmt"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/alexander-danilenko/shipnotes/internal/domain/routing/conditions"
)

// DefaultCommitSubjectRegex is the ticket-key pattern used when the config sets
// no jira.commit_subject_regex: a `PROJ-123` key at the start of the subject.
const DefaultCommitSubjectRegex = "/^[a-z]+-[0-9]+/i"

// Config is the whole shipnotes configuration, as read from .shipnotes.yml and
// .shipnotes.local.yml. Its yaml tags are the config keys a user writes, so do
// not rename them: they are the file format.
type Config struct {
	EnvFiles      []string       `yaml:"env_files"`
	Groups        []Group        `yaml:"groups"`
	Routing       []Rule         `yaml:"routing"`
	Preprocessors []Preprocessor `yaml:"preprocessors"`
	Jira          Jira           `yaml:"jira"`
	Git           Git            `yaml:"git"`
	Github        Github         `yaml:"github"`
	Markdown      Markdown       `yaml:"markdown"`
}

// Markdown holds how the Markdown output is written.
type Markdown struct {
	// Template is a Go text/template the notes are rendered with. It reads the
	// same data --format=json writes. Empty means the built-in template.
	Template string `yaml:"template"`
}

// Group is one output group. The order of Config.Groups is the order the
// groups appear in the notes.
type Group struct {
	Name        string `yaml:"name"`
	Description string `yaml:"description"`
}

// Jira holds the Jira connection and how commits are tied to tickets. Nothing in
// it is used unless Enabled is true.
type Jira struct {
	Enabled            bool      `yaml:"enabled"`
	BaseURL            string    `yaml:"base_url"`
	Email              string    `yaml:"email"`
	Token              string    `yaml:"token"`
	CommitSubjectRegex string    `yaml:"commit_subject_regex"`
	CommitBodyRegex    string    `yaml:"commit_body_regex"`
	Projects           []Project `yaml:"projects"`
	Filter             Filter    `yaml:"filter"`
}

// Filter limits the release to the tickets a JQL query returns. It runs when JQL
// is non-empty; there is no separate on/off switch. Tickets outside the result
// stay in the notes, marked as not matching; a `ticket_filter_match: false`
// routing rule routes their commits.
type Filter struct {
	JQL string `yaml:"jql"`
}

// Project names one Jira project and fixes its place in the output order. In
// YAML it is a one-entry map from project key to display name: `- FE: Consumer`.
type Project struct {
	Key  string
	Name string
}

// UnmarshalYAML reads the one-entry `KEY: Name` map form of a project.
func (p *Project) UnmarshalYAML(node *yaml.Node) error {
	if node.Kind != yaml.MappingNode || len(node.Content) != 2 || node.Content[1].Kind != yaml.ScalarNode {
		return shapeError(node, "a project must be one `KEY: Name` entry")
	}

	p.Key = node.Content[0].Value
	p.Name = node.Content[1].Value

	return nil
}

// Git holds where the release range starts and which ref holds shipped work.
type Git struct {
	Remote     string `yaml:"remote"`
	LastRef    string `yaml:"last_ref"`
	ShippedRef string `yaml:"shipped_ref"`
}

// Github holds the repository used for commit and pull-request links: a URL,
// an SSH remote, or the `org/repo` shorthand. Empty means "infer from the remote".
type Github struct {
	Repo string `yaml:"repo"`
}

// Preprocessor names one step that rewrites the commit text after routing and
// before the output is built. Listing a name turns the step on.
type Preprocessor string

// The preprocessors.
const (
	// PreprocessorGithubLinks turns "(#123)" and short commit hashes into
	// Markdown links, for pull requests and commits that exist on GitHub.
	PreprocessorGithubLinks Preprocessor = "github_markdown_links"
	// PreprocessorJiraLinks turns a commit's own ticket keys into Markdown
	// links to the tickets.
	PreprocessorJiraLinks Preprocessor = "jira_markdown_links"
)

// The combinator keys of a routing condition. Every other condition key is a
// leaf condition from the routing conditions registry.
const (
	CombinatorAnd = "and"
	CombinatorOr  = "or"
	CombinatorNot = "not"
)

// keyActions is the one key of a routing rule that is not a condition.
const keyActions = "actions"

// Rule is one routing rule: conditions that must all hold, and the actions to
// apply when they do. Rules run in config order. In YAML it is one map: the
// `actions` key, and any number of condition keys.
type Rule struct {
	When    Conditions
	Actions []Action
}

// Conditions is one YAML map of condition keys. Every condition in it must
// hold; an empty map holds for every commit.
type Conditions []Condition

// Condition is one key of a condition map. Key is a combinator (and, or, not)
// or a registered condition key. A combinator holds its nested maps in Groups:
// one per list item for and/or, exactly one for not. A leaf holds its value in
// Regex or Bool, matching its registered value kind.
type Condition struct {
	Key    string
	Regex  string
	Bool   bool
	Groups []Conditions
}

// UnmarshalYAML reads a rule map. It only builds values: every shape problem
// (an unknown key, a list where one regex belongs, an empty `or`) is reported
// by checkKeys, which knows the key's full path.
func (r *Rule) UnmarshalYAML(node *yaml.Node) error {
	if node.Kind != yaml.MappingNode {
		return nil
	}

	for i := 0; i+1 < len(node.Content); i += 2 {
		key, value := node.Content[i].Value, node.Content[i+1]

		if key == keyActions {
			if err := value.Decode(&r.Actions); err != nil {
				return err
			}

			continue
		}

		r.When = append(r.When, conditionFrom(key, value)...)
	}

	return nil
}

// conditionsFrom reads one condition map, skipping what is not one.
func conditionsFrom(node *yaml.Node) Conditions {
	var all Conditions

	if node.Kind != yaml.MappingNode {
		return all
	}

	for i := 0; i+1 < len(node.Content); i += 2 {
		all = append(all, conditionFrom(node.Content[i].Value, node.Content[i+1])...)
	}

	return all
}

// conditionFrom reads one condition key and its value. It returns no
// condition for a key or value checkKeys reports.
func conditionFrom(key string, value *yaml.Node) []Condition {
	condition := Condition{Key: key}

	switch key {
	case CombinatorAnd, CombinatorOr:
		if value.Kind != yaml.SequenceNode {
			return nil
		}

		for _, item := range value.Content {
			condition.Groups = append(condition.Groups, conditionsFrom(item))
		}

		return []Condition{condition}
	case CombinatorNot:
		condition.Groups = []Conditions{conditionsFrom(value)}

		return []Condition{condition}
	}

	definition, ok := conditions.Lookup(key)
	if !ok || value.Kind != yaml.ScalarNode {
		return nil
	}

	switch definition.Value {
	case conditions.Regex:
		condition.Regex = value.Value
	case conditions.Bool:
		if value.Decode(&condition.Bool) != nil {
			return nil
		}
	}

	return []Condition{condition}
}

// ActionKind names what a routing action does.
type ActionKind string

// The routing actions. AddGroup carries a group name; Skip and Break are bare words.
const (
	ActionAddGroup ActionKind = "add_group"
	ActionSkip     ActionKind = "skip"
	ActionBreak    ActionKind = "break"
)

// Action is one routing action. In YAML it is either a bare word (`skip`,
// `break`) or a one-entry map (`add_group: Fixes`).
type Action struct {
	Kind  ActionKind
	Group string // set only for ActionAddGroup
}

// UnmarshalYAML reads the bare-word and `add_group:` forms of an action.
func (a *Action) UnmarshalYAML(node *yaml.Node) error {
	if node.Kind == yaml.ScalarNode {
		if kind := ActionKind(node.Value); kind == ActionSkip || kind == ActionBreak {
			a.Kind = kind

			return nil
		}

		return shapeError(node, fmt.Sprintf("unknown action %q (want skip, break, or add_group: <name>)", node.Value))
	}

	if node.Kind == yaml.MappingNode && len(node.Content) == 2 &&
		node.Content[0].Value == string(ActionAddGroup) && node.Content[1].Kind == yaml.ScalarNode {
		a.Kind = ActionAddGroup
		a.Group = strings.TrimSpace(node.Content[1].Value)

		return nil
	}

	return shapeError(node, "an action must be skip, break, or add_group: <name>")
}

// shapeError reports a value of the wrong shape at node's line. It returns a
// *yaml.TypeError rather than a plain error because yaml.v3 stops decoding at a
// plain error, but collects type errors and keeps going, so the user sees every
// problem in the file at once.
func shapeError(node *yaml.Node, message string) error {
	return &yaml.TypeError{Errors: []string{fmt.Sprintf("line %d: %s", node.Line, message)}}
}
