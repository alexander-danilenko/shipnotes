package config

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
