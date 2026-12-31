package cli

import (
	"os"
	"path/filepath"
)

// resolveRepoDir decides which directory git commands run in, using this
// priority order:
//  1. the --repo-dir flag
//  2. the SHIPNOTES_REPO_DIR environment variable
//  3. the PWD environment variable (the user's original directory)
//  4. the current working directory
//
// For options 3 and 4 it walks upward looking for a .git directory.
func resolveRepoDir(repoDirFlag string) (string, error) {
	if repoDirFlag != "" {
		return filepath.Abs(repoDirFlag)
	}

	if envDir := os.Getenv("SHIPNOTES_REPO_DIR"); envDir != "" {
		return filepath.Abs(envDir)
	}

	if pwd := os.Getenv("PWD"); pwd != "" {
		return findGitRoot(pwd), nil
	}

	cwd, err := os.Getwd()
	if err != nil {
		return "", err
	}

	return findGitRoot(cwd), nil
}

// workdirPaths returns the --workdir folders in the form that git gets and the
// notes record: clean, with "/", and relative to the repository directory. An
// absolute folder that is not below it, for example because one of the two goes
// through a symlink, stays absolute, and git decides if it is in the repository.
func workdirPaths(repoDir string, folders []string) []string {
	paths := make([]string, 0, len(folders))

	for _, folder := range folders {
		if relative, err := filepath.Rel(repoDir, folder); err == nil && filepath.IsLocal(relative) {
			folder = relative
		}

		paths = append(paths, filepath.ToSlash(filepath.Clean(folder)))
	}

	return paths
}

// findGitRoot walks upward from start looking for a directory that contains a
// .git entry. It returns the first match, or start itself if none is found.
func findGitRoot(start string) string {
	dir := start
	for {
		//nolint:gosec // G703: we deliberately walk the user's own directory tree to find the repo root.
		if _, err := os.Stat(filepath.Join(dir, ".git")); err == nil {
			return dir
		}

		parent := filepath.Dir(dir)
		if parent == dir {
			return start
		}

		dir = parent
	}
}
