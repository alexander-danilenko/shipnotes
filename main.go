// Command shipnotes generates release notes from git history: it sorts the
// commits since the last release into groups with the commit parsers in
// .shipnotes.yml, optionally links them to their Jira tickets, and writes the
// notes as Markdown or JSON.
//
// Usage:
//
//	shipnotes init <template>
//	shipnotes [<ref>] [-o FILE] [--format markdown|json] [--<config.key>=<value> ...]
//	shipnotes render <notes.json | -> [--template FILE] [-o FILE]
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
	"runtime/debug"
	"strings"

	"github.com/alexander-danilenko/shipnotes/internal/cli"
)

func main() {
	var mainVersion string
	if build, ok := debug.ReadBuildInfo(); ok {
		mainVersion = build.Main.Version
	}

	os.Exit(cli.Run(os.Args[1:], releaseVersion(mainVersion), os.Stdout, os.Stderr))
}

// releaseVersion turns the module version Go embeds in the binary into the
// version `shipnotes --version` reports. The release tag is the one source of
// the version: a build of a `v1.2.0` tag (GoReleaser, or `go install ...@v1.2.0`)
// embeds "v1.2.0" and reports "1.2.0". Every other build reports "dev": an
// untagged commit embeds a pseudo-version, uncommitted changes add "+dirty",
// and a build without git embeds "(devel)".
func releaseVersion(mainVersion string) string {
	version, tagged := strings.CutPrefix(mainVersion, "v")
	if !tagged || strings.ContainsAny(version, "-+") {
		return cli.DevVersion
	}

	return version
}
