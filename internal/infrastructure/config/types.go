package config

import (
	"fmt"
	"strings"

	"gopkg.in/yaml.v3"
)

// DefaultCommitSubjectRegex is the ticket-key pattern used when the config sets
// no jira.commit_subject_regex: a `PROJ-123` key at the start of the subject.
const DefaultCommitSubjectRegex = "/^[a-z]+-[0-9]+/i"

// Config is the whole shipnotes configuration, as read from .shipnotes.yml and
// .shipnotes.local.yml. Its yaml tags are the config keys a user writes, so do
// not rename them: they are the file format.
type Config struct {
	EnvFiles []string `yaml:"env_files"`
	Groups   []Group  `yaml:"groups"`
	Jira     Jira     `yaml:"jira"`
	Git      Git      `yaml:"git"`
	Github   Github   `yaml:"github"`
	Markdown Markdown `yaml:"markdown"`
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
//
// ReplaceTicketLink rewrites each commit's topic and body so that the ticket
// keys the commit regexes found become Markdown links to the tickets.
type Jira struct {
	Enabled            bool      `yaml:"enabled"`
	BaseURL            string    `yaml:"base_url"`
	Email              string    `yaml:"email"`
	Token              string    `yaml:"token"`
	CommitSubjectRegex string    `yaml:"commit_subject_regex"`
	CommitBodyRegex    string    `yaml:"commit_body_regex"`
	Projects           []Project `yaml:"projects"`
	Filter             Filter    `yaml:"filter"`
	ReplaceTicketLink  bool      `yaml:"replace_ticket_link"`
}

// Filter limits the release to the tickets a JQL query returns. It runs when JQL
// is non-empty; there is no separate on/off switch. Tickets outside the result
// stay in the notes, marked as not matching; a ticket_filter_mismatch parser
// routes their commits.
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

// Git holds where the release range starts and how its commits are classified.
type Git struct {
	Remote        string   `yaml:"remote"`
	LastRef       string   `yaml:"last_ref"`
	ShippedRef    string   `yaml:"shipped_ref"`
	CommitParsers []Parser `yaml:"commit_parsers"`
}

// Github holds the repository used for commit and pull-request links: a URL,
// an SSH remote, or the `org/repo` shorthand. Empty means "infer from the remote".
//
// ReplacePullRequestLinks and ReplaceHashLinks rewrite each commit's topic and
// body so that "(#123)" and short commit hashes become Markdown links, but only
// for pull requests and commits that exist on GitHub. Both need a GitHub
// repository.
type Github struct {
	Repo                    string `yaml:"repo"`
	ReplacePullRequestLinks bool   `yaml:"replace_pr_links"`
	ReplaceHashLinks        bool   `yaml:"replace_hash_links"`
}

// Parser is one commit parser: conditions that must all match a commit, and the
// actions to apply when they do. Parsers run in config order.
type Parser struct {
	Subject              Patterns `yaml:"subject"`
	SubjectNot           Patterns `yaml:"subject_not"`
	Body                 Patterns `yaml:"body"`
	BodyNot              Patterns `yaml:"body_not"`
	TicketStatusLabel    Patterns `yaml:"ticket_status_label"`
	TicketStatusLabelNot Patterns `yaml:"ticket_status_label_not"`
	TicketTitle          Patterns `yaml:"ticket_title"`
	TicketTitleNot       Patterns `yaml:"ticket_title_not"`
	AlreadyShipped       *bool    `yaml:"already_shipped"` // nil: no condition; false: only commits not yet shipped
	// nil: no condition; true: the commit carries a ticket outside jira.filter.jql.
	TicketFilterMismatch *bool    `yaml:"ticket_filter_mismatch"`
	Actions              []Action `yaml:"actions"`
}

// Patterns is a list of `/pattern/flags` regex literals. YAML may give a single
// string or a list of strings; both decode to a list.
type Patterns []string

// UnmarshalYAML accepts either one string or a list of strings.
func (p *Patterns) UnmarshalYAML(node *yaml.Node) error {
	if node.Kind == yaml.ScalarNode {
		*p = Patterns{node.Value}

		return nil
	}

	var list []string
	if err := node.Decode(&list); err != nil {
		return err
	}

	*p = list

	return nil
}

// ActionKind names what a parser action does.
type ActionKind string

// The parser actions. AddGroup carries a group name; Skip and Break are bare words.
const (
	ActionAddGroup ActionKind = "add_group"
	ActionSkip     ActionKind = "skip"
	ActionBreak    ActionKind = "break"
)

// Action is one parser action. In YAML it is either a bare word (`skip`,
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
