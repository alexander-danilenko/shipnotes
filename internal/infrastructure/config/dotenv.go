package config

import (
	"bufio"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// loadEnvFiles loads each file in paths, in order, with loadEnvFile.
// Relative paths are joined to baseDir.
func loadEnvFiles(baseDir string, paths []string) error {
	home, homeErr := os.UserHomeDir()

	for _, path := range paths {
		switch {
		case path == "~" || strings.HasPrefix(path, "~/"):
			if homeErr != nil {
				return fmt.Errorf("could not expand env file %q: %w", path, homeErr)
			}

			path = filepath.Join(home, strings.TrimPrefix(path, "~"))
		case !filepath.IsAbs(path):
			path = filepath.Join(baseDir, path)
		}

		if err := loadEnvFile(path); err != nil {
			return err
		}
	}

	return nil
}

// loadEnvFile copies the variables defined in one env file into the process
// environment. Variables already present are left untouched, so a real
// environment variable, or one an earlier file set, takes precedence. A
// missing file is not an error; a file that cannot be read is.
func loadEnvFile(path string) error {
	file, err := os.Open(path) //nolint:gosec // path comes from the user's own env_files config.
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}

	if err != nil {
		return fmt.Errorf("could not open env file %q: %w", path, err)
	}

	defer file.Close()

	scanner := bufio.NewScanner(file)
	for scanner.Scan() {
		key, value, ok := parseDotEnvLine(scanner.Text())
		if !ok {
			continue
		}

		if _, alreadySet := os.LookupEnv(key); alreadySet {
			continue
		}

		_ = os.Setenv(key, value)
	}

	// Scan stops on a read error (or a line over 64 KiB) exactly as it stops at
	// the end of the file, so without this check the rest of the file would be
	// silently skipped.
	if err := scanner.Err(); err != nil {
		return fmt.Errorf("could not read env file %q: %w", path, err)
	}

	return nil
}

// parseDotEnvLine turns a single line of a .env file into a key/value pair.
// It understands comments (# ...), blank lines, an optional "export " prefix,
// and values wrapped in single or double quotes. It returns ok=false for lines
// that do not define a variable.
func parseDotEnvLine(line string) (key, value string, ok bool) {
	trimmed := strings.TrimSpace(line)
	if trimmed == "" || strings.HasPrefix(trimmed, "#") {
		return "", "", false
	}

	trimmed = strings.TrimPrefix(trimmed, "export ")

	name, rawValue, found := strings.Cut(trimmed, "=")
	if !found {
		return "", "", false
	}

	name = strings.TrimSpace(name)
	if name == "" {
		return "", "", false
	}

	return name, unquoteDotEnvValue(strings.TrimSpace(rawValue)), true
}

// unquoteDotEnvValue removes a matching pair of surrounding quotes, if present.
func unquoteDotEnvValue(value string) string {
	const minQuotedLength = 2 // An opening and a closing quote.
	if len(value) >= minQuotedLength {
		first, last := value[0], value[len(value)-1]
		if (first == '"' && last == '"') || (first == '\'' && last == '\'') {
			return value[1 : len(value)-1]
		}
	}

	return value
}
