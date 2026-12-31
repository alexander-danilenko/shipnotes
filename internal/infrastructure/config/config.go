package config

import (
	"gopkg.in/yaml.v3"
)

// Config is the whole shipnotes configuration: the embedded default config
// (templates/default.config_template.yml, which holds every default), with
// .shipnotes.yml, .shipnotes.local.yml and the overrides over it. Its yaml
// tags are the config keys a user writes, so do not rename them: they are the
// file format.
type Config struct {
	EnvFiles      []string       `yaml:"env_files"`
	Groups        []Group        `yaml:"groups"`
	Routing       []Rule         `yaml:"routing"`
	Preprocessors []Preprocessor `yaml:"preprocessors"`
	FailOn        []FailCheck    `yaml:"fail_on"`
	Jira          Jira           `yaml:"jira"`
	Git           Git            `yaml:"git"`
	Github        Github         `yaml:"github"`
	Markdown      Markdown       `yaml:"markdown"`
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

// Jira holds the Jira connection and how commits are tied to tickets. Nothing in
// it is used unless Enabled is true.
type Jira struct {
	Enabled            bool        `yaml:"enabled"`
	BaseURL            string      `yaml:"base_url"`
	Email              string      `yaml:"email"`
	Token              string      `yaml:"token"`
	CommitSubjectRegex string      `yaml:"commit_subject_regex"`
	CommitBodyRegex    string      `yaml:"commit_body_regex"`
	Projects           []Project   `yaml:"projects"`
	Fields             []JiraField `yaml:"fields"`
	Filter             Filter      `yaml:"filter"`
}

// JiraField is one Jira field to load onto every ticket. In YAML it is a
// one-entry map from the alias a template uses to a Jira field ID or exact
// field name: `- flagged: customfield_10002`.
type JiraField struct {
	// Alias is the key the field has in the notes: `ticket.fields.<alias>`.
	Alias string
	// Field is a Jira field ID (`customfield_10002`, `labels`) or an exact field name (`Flagged`).
	Field string
	// Source says where the entry was set, such as `.shipnotes.yml:12` or
	// `flag --jira.fields`, so a warning about it can point there. It is filled
	// in at validation, not read from YAML.
	Source string
}

// UnmarshalYAML reads the one-entry `alias: field` map form of a Jira field.
func (f *JiraField) UnmarshalYAML(node *yaml.Node) error {
	if node.Kind != yaml.MappingNode || len(node.Content) != 2 || node.Content[1].Kind != yaml.ScalarNode {
		return shapeError(node, "a Jira field must be one `alias: field` entry")
	}

	f.Alias = node.Content[0].Value
	f.Field = node.Content[1].Value

	return nil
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

// Group is one output group. The order of Config.Groups is the order the
// groups appear in the notes.
type Group struct {
	Name        string `yaml:"name"`
	Description string `yaml:"description"`
}

// Markdown holds how the Markdown output is written.
type Markdown struct {
	// Template is a minijinja template the notes are rendered with. It reads the
	// same data --format=json writes. Its default, the built-in template, is in
	// the default config; an empty template is a validation error.
	Template string `yaml:"template"`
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

// FailCheck names one run-wide release gate check listed under fail_on. When
// it finds anything, the run still writes its notes, then exits with code 2.
type FailCheck string

// The fail_on checks.
const (
	// FailOnMissingTickets fails the gate for each ticket the Jira filter
	// returned that no commit in the range (with --workdir: no selected commit)
	// carries. It needs Jira and jira.filter.jql.
	FailOnMissingTickets FailCheck = "missing_tickets"
	// FailOnUngrouped fails the gate for each commit no routing rule put in a
	// group.
	FailOnUngrouped FailCheck = "ungrouped"
)
