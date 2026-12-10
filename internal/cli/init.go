package cli

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/alexander-danilenko/shipnotes/templates"
)

// schemaOnMaster is the part of a template's $schema URL that names the master
// branch; init swaps it for this release's tag, so an editor checks the
// written config against the schema of the binary that wrote it.
const schemaOnMaster = "/shipnotes/master/schema/"

// configFileNames are the spellings of the main config file. init refuses to
// write when any of them exists, so it never shadows or replaces a config.
var configFileNames = []string{".shipnotes.yml", ".shipnotes.yaml"}

// configFileMode is a source file's mode: the config is meant to be committed,
// so it holds no secret and is readable by everyone.
const configFileMode = 0o644

// writeStarterConfig writes the named template as .shipnotes.yml into dir and
// returns its path. It fails, leaving every file untouched, when the template
// does not exist or a config file already exists. The default config is not a
// template init writes: a copy in the repository would pin every default.
func writeStarterConfig(dir, template, version string) (string, error) {
	text, ok := templates.Get(template)
	if !ok || template == templates.DefaultName {
		return "", fmt.Errorf("unknown template %q: expected one of %s", template, strings.Join(templates.Names(), ", "))
	}

	for _, name := range configFileNames {
		existing := filepath.Join(dir, name)
		if _, err := os.Stat(existing); err == nil {
			return "", fmt.Errorf("%s already exists; init never overwrites a config", existing)
		}
	}

	path := filepath.Join(dir, configFileNames[0])

	// O_EXCL makes the no-overwrite rule hold even if the file appears between
	// the check above and this write.
	const createOnly = os.O_WRONLY | os.O_CREATE | os.O_EXCL

	file, err := os.OpenFile(path, createOnly, configFileMode) //nolint:gosec // G304: the repo root the user chose.
	if errors.Is(err, fs.ErrExist) {
		return "", fmt.Errorf("%s already exists; init never overwrites a config", path)
	}

	if err != nil {
		return "", err
	}

	_, err = file.WriteString(strings.Replace(text, schemaOnMaster, "/shipnotes/"+schemaRef(version)+"/schema/", 1))
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}

	if err != nil {
		return "", fmt.Errorf("writing %s: %w", path, err)
	}

	return path, nil
}
