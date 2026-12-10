package config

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
