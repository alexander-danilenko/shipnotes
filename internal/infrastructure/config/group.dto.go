package config

// Group is one output group. The order of Config.Groups is the order the
// groups appear in the notes.
type Group struct {
	Name        string `yaml:"name"`
	Description string `yaml:"description"`
}
