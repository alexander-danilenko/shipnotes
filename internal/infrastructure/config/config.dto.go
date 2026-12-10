package config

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
	FailOn        []FailCheck    `yaml:"fail_on"`
	Jira          Jira           `yaml:"jira"`
	Git           Git            `yaml:"git"`
	Github        Github         `yaml:"github"`
	Markdown      Markdown       `yaml:"markdown"`
}
