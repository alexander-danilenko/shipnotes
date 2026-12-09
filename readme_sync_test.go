package main

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// readmeName is the file every package and layer folder under internal/ holds.
const readmeName = "README.md"

// fileMapHeading starts the README section that lists the folder's entries.
const fileMapHeading = "## File map"

// roleGroups maps a file's role suffix to the File map group it is listed
// under, in the order a README lists its groups. The first matching suffix
// wins, so the test suffix comes before the role suffixes.
var roleGroups = []struct{ suffix, group string }{
	{"_test.go", "Tests"},
	{".module.go", "Module"},
	{".controller.go", "Controller"},
	{".service.go", "Services"},
	{".entity.go", "Entities"},
	{".condition.go", "Conditions"},
	{".port.go", "Ports"},
	{".adapter.go", "Adapters"},
	{".mapper.go", "Mappers"},
	{".dto.go", "DTOs"},
	{".enum.go", "Enums"},
	{".errors.go", "Errors"},
}

// groupOf returns the File map group an entry belongs under: its role group,
// "Package doc" for doc.go, "Helpers" for any other Go file, "Folders" for a
// sub-folder and "Other" for any other file.
func groupOf(entry string) string {
	switch {
	case strings.HasSuffix(entry, "/"):
		return "Folders"
	case entry == "doc.go":
		return "Package doc"
	}

	for _, role := range roleGroups {
		if strings.HasSuffix(entry, role.suffix) {
			return role.group
		}
	}

	if strings.HasSuffix(entry, ".go") {
		return "Helpers"
	}

	return "Other"
}

// needsReadme reports whether dir is a package or a layer: a folder that holds
// Go files, or a sub-folder that does. Folders of assets alone (such as
// markdown/templates) do not.
func needsReadme(t *testing.T, dir string) bool {
	t.Helper()

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}

	for _, entry := range entries {
		if entry.IsDir() && needsReadme(t, filepath.Join(dir, entry.Name())) {
			return true
		}

		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".go") {
			return true
		}
	}

	return false
}

// actualEntries lists what dir holds, as a File map names it: each file, and
// each sub-folder with a trailing slash. The README itself is left out.
func actualEntries(t *testing.T, dir string) []string {
	t.Helper()

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}

	var names []string

	for _, entry := range entries {
		switch {
		case entry.IsDir():
			names = append(names, entry.Name()+"/")
		case entry.Name() != readmeName:
			names = append(names, entry.Name())
		}
	}

	return names
}

// fileMap reads the File map of a README: the first ```text block after the
// "## File map" heading. An unindented line names a group; an indented line
// lists one entry as its first word, followed by its description. It returns
// each entry with the group it is listed under.
func fileMap(t *testing.T, path string) map[string]string {
	t.Helper()

	file, err := os.Open(path)
	if err != nil {
		t.Fatalf("%s is missing: every package and layer under internal/ has one (CLAUDE.md, \"Package READMEs\")", path)
	}
	defer file.Close()

	listed := map[string]string{}
	inSection, inBlock, group := false, false, ""
	scanner := bufio.NewScanner(file)

	for scanner.Scan() {
		line := scanner.Text()

		switch {
		case !inSection:
			inSection = strings.TrimSpace(line) == fileMapHeading
		case !inBlock && strings.HasPrefix(line, "```text"):
			inBlock = true
		case inBlock && strings.HasPrefix(line, "```"):
			return listed
		case inBlock && strings.TrimSpace(line) == "":
		case inBlock && !strings.HasPrefix(line, " "):
			group = strings.TrimSpace(line)
		case inBlock:
			entry := strings.Fields(line)[0]
			if _, seen := listed[entry]; seen {
				t.Errorf("%s lists %s twice", path, entry)
			}

			listed[entry] = group
		}
	}

	if err := scanner.Err(); err != nil {
		t.Fatal(err)
	}

	t.Errorf("%s has no %q section with a ```text block", path, fileMapHeading)

	return listed
}

// TestReadmeFileMapsMatchTheirFolders fails when a package or layer under
// internal/ has no README.md, or its File map is out of step with the folder:
// an entry missing, an entry that no longer exists, or an entry under the
// wrong role group.
func TestReadmeFileMapsMatchTheirFolders(t *testing.T) {
	err := filepath.WalkDir("internal", func(dir string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}

		if !entry.IsDir() || dir == "internal" || !needsReadme(t, dir) {
			return nil
		}

		readme := filepath.Join(dir, readmeName)
		listed := fileMap(t, readme)
		actual := actualEntries(t, dir)

		for _, name := range actual {
			group, ok := listed[name]

			switch {
			case !ok:
				t.Errorf("%s: File map does not list %s", readme, name)
			case group != groupOf(name):
				t.Errorf("%s: %s is listed under %q, want %q", readme, name, group, groupOf(name))
			}
		}

		for name := range listed {
			if !slices.Contains(actual, name) {
				t.Errorf("%s: File map lists %s, which is not in the folder", readme, name)
			}
		}

		return nil
	})
	if err != nil {
		t.Fatal(fmt.Errorf("walking internal/: %w", err))
	}
}
