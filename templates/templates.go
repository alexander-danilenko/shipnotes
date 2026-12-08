// Package templates holds the config templates `shipnotes init <name>` writes.
// Each is a file named <name>.config_template.yml in this folder, embedded in
// the binary, so adding a template is adding a file.
package templates

import (
	"embed"
	"io/fs"
	"slices"
	"strings"
)

// suffix ends every template's file name; the part before it is the name.
const suffix = ".config_template.yml"

//go:embed *.config_template.yml
var files embed.FS

// Names returns the template names, sorted.
func Names() []string {
	entries, _ := fs.ReadDir(files, ".") // an embed.FS root always reads

	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		names = append(names, strings.TrimSuffix(entry.Name(), suffix))
	}

	slices.Sort(names)

	return names
}

// Get returns the named template's text, and false when there is no such
// template.
func Get(name string) (string, bool) {
	text, err := files.ReadFile(name + suffix) // an unknown or odd name fails here

	return string(text), err == nil
}
