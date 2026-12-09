package config

import (
	"strconv"
	"strings"
)

// Problem is one thing wrong with the config. Path is the dotted key path,
// such as `routing[3].subject`. Source says where the value came
// from: a config file (with Line set), `env SHIPNOTES_…`, or `flag --…`.
type Problem struct {
	Gate    Gate
	Path    string
	Source  string
	Line    int
	Message string
}

func (p Problem) String() string {
	var parts []string

	switch {
	case p.Source != "" && p.Line > 0:
		parts = append(parts, p.Source+" line "+strconv.Itoa(p.Line))
	case p.Source != "":
		parts = append(parts, p.Source)
	case p.Line > 0:
		parts = append(parts, "line "+strconv.Itoa(p.Line))
	}

	if p.Path != "" {
		parts = append(parts, p.Path)
	}

	return strings.Join(append(parts, p.Message), ": ")
}
