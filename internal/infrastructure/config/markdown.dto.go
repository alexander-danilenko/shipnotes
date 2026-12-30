package config

// Markdown holds how the Markdown output is written.
type Markdown struct {
	// Template is a minijinja template the notes are rendered with. It reads the
	// same data --format=json writes. Its default, the built-in template, is in
	// the default config; an empty template is a validation error.
	Template string `yaml:"template"`
}
