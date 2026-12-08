// Command shipnotes generates release notes from git history: it sorts the
// commits since the last release into groups with the commit parsers in
// .shipnotes.yml, optionally links them to their Jira tickets, and writes the
// notes as Markdown or JSON.
//
// Usage:
//
//	shipnotes init <template>
//	shipnotes [<ref>] [-o FILE] [--format markdown|json] [--<config.key>=<value> ...]
//
// It is a single static binary: at runtime it needs only the git command, and
// network access to the Jira REST API when Jira is enabled.
//
// The code is organized as a DDD / hexagonal architecture:
//
//   - internal/domain         — entities and ports (the core; no I/O)
//   - internal/application     — the use-case orchestration
//   - internal/infrastructure  — adapters: git, Jira, markdown, config, terminal
//   - internal/cli             — the command-line interface and composition root
package main

import (
	"os"

	"github.com/alexander-danilenko/shipnotes/internal/cli"
)

// version is the semantic version (semver.org) reported by `shipnotes --version`.
// It is the one source of the release version: when a push to main changes it,
// .github/workflows/release.yml tags v<version> and GoReleaser publishes the
// release (see "Releases" in CLAUDE.md).
const version = "1.0.7"

func main() {
	os.Exit(cli.Run(os.Args[1:], version))
}
