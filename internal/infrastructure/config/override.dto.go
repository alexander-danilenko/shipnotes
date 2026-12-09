package config

// Override is one value given for a config key from outside the config files:
// an env var or a `--<dotted.path>=<value>` flag.
type Override struct {
	Path   string // the dotted key path, such as `jira.filter.jql`
	Op     Op
	Value  string // the raw text, read by the key's kind when applied
	Source string // where it came from, such as `env SHIPNOTES_JIRA_TOKEN`; never holds the value, which may be a secret
}
