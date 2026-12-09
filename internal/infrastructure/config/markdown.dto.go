package config

// Markdown holds how the Markdown output is written.
type Markdown struct {
	// Template is a Go text/template the notes are rendered with. It reads the
	// same data --format=json writes. Empty means the built-in template.
	Template string `yaml:"template"`
}
