package config

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/alexander-danilenko/shipnotes/templates"
	"gopkg.in/yaml.v3"
)

// DefaultSource is the Source of a problem in the embedded default config.
// String adds the file name and line: `built-in default (default.config_template.yml:12)`.
const DefaultSource = "built-in default"

// Problem is one thing wrong with the config. Path is the dotted key path,
// such as `routing[3].subject`. Source says where the value came
// from: a config file (with Line set), DefaultSource, `env SHIPNOTES_…`, or
// `flag --…`.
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
	case p.Source == DefaultSource && p.Line > 0:
		parts = append(parts, DefaultSource+" ("+templates.DefaultFile+":"+strconv.Itoa(p.Line)+")")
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

// ValidationError lists every problem found at one gate. Validation stops at
// the first gate that finds any, and reports all of that gate's problems at
// once so the user can fix them in one pass.
type ValidationError struct {
	Gate     Gate
	Problems []Problem
}

func (e *ValidationError) Error() string {
	parts := make([]string, 0, len(e.Problems))
	for _, problem := range e.Problems {
		parts = append(parts, problem.String())
	}

	return "config " + e.Gate.String() + " failed: " + strings.Join(parts, "; ")
}

// AsValidationError unwraps err into a *ValidationError when possible, so the
// caller can print the problems one per line.
func AsValidationError(err error) (*ValidationError, bool) {
	return errors.AsType[*ValidationError](err)
}

// shapeError reports a value of the wrong shape at node's line. It returns a
// *yaml.TypeError rather than a plain error because yaml.v3 stops decoding at a
// plain error, but collects type errors and keeps going, so the user sees every
// problem in the file at once.
func shapeError(node *yaml.Node, message string) error {
	return &yaml.TypeError{Errors: []string{fmt.Sprintf("line %d: %s", node.Line, message)}}
}
