// Package templates holds the config templates `shipnotes init <name>` writes,
// and the default config every run starts from. Each is a file named
// <name>.config_template.yml in this folder, embedded in the binary, so adding
// a template is adding a file.
package templates

import (
	"embed"
	"io/fs"
	"slices"
	"strings"
)

// suffix ends every template's file name; the part before it is the name.
const suffix = ".config_template.yml"

// DefaultName names the default config: the lowest config layer of every run,
// and the reference for every key. It is not an init template: writing it into
// a repository would pin its values there and stop them following new releases.
const DefaultName = "default"

// DefaultFile is the default config's file name, which config problems in it
// point at.
const DefaultFile = DefaultName + suffix

//go:embed *.config_template.yml
var files embed.FS

// Names returns the names of the templates init can write, sorted. The default
// config is left out.
func Names() []string {
	entries, _ := fs.ReadDir(files, ".") // an embed.FS root always reads

	names := make([]string, 0, len(entries))
	for _, entry := range entries {
		if name := strings.TrimSuffix(entry.Name(), suffix); name != DefaultName {
			names = append(names, name)
		}
	}

	slices.Sort(names)

	return names
}

// Get returns the named template's text, the default config included, and
// false when there is no such template.
func Get(name string) (string, bool) {
	text, err := files.ReadFile(name + suffix) // an unknown or odd name fails here

	return string(text), err == nil
}
