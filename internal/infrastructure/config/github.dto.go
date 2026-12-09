package config

// Github holds the repository used for commit and pull-request links: a URL,
// an SSH remote, or the `org/repo` shorthand. Empty means "infer from the remote".
type Github struct {
	Repo string `yaml:"repo"`
}
