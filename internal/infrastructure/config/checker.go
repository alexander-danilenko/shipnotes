package config

import (
	"errors"
	"fmt"
	"net/mail"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/alexander-danilenko/shipnotes/internal/domain/routing"
	"github.com/alexander-danilenko/shipnotes/internal/infrastructure/markdown"
	"gopkg.in/yaml.v3"
)

// Gate is one of the three points where the config is validated (R10–R12).
// Each gate checks a later, more complete version of the config, so a problem
// is reported at the earliest place it could come from.
type Gate int

// The three validation gates, in the order they run.
const (
	// GatePrimary checks .shipnotes.yml on its own.
	GatePrimary Gate = iota + 1
	// GateFileSystem checks .shipnotes.yml with .shipnotes.local.yml merged over it.
	GateFileSystem
	// GateOverrides checks the final config, after env and flag overrides, and
	// is the only gate that requires values to be present.
	GateOverrides
)

func (g Gate) String() string {
	names := map[Gate]string{GatePrimary: "primary", GateFileSystem: "file system", GateOverrides: "overrides"}

	return fmt.Sprintf("gate %d (%s)", int(g), names[g])
}

// newChecker returns a checker for one gate's tree.
func newChecker(gate Gate, root *yaml.Node, from sources) *checker {
	return &checker{gate: gate, root: root, from: from, owners: from.owners()}
}

// run decodes the tree and applies the rules every gate shares; at
// GateOverrides it adds the checks for values a run requires.
func (c *checker) run() Config {
	config, err := decode(c.root)
	if err != nil {
		// Each file and each override is decoded on its own before this, so
		// this only reports a mismatch those earlier checks could not see.
		c.problems = append(c.problems, decodeProblems(err)...)
	}

	c.rules(config)
	c.patterns(config)
	c.preprocessors(config)
	c.failOn(config)
	c.markdownTemplate(config.Markdown.Template)
	c.jiraFieldSources(config.Jira.Fields)

	if c.gate == GateOverrides {
		c.required(config)
	}

	return config
}

// checker collects the problems of one tree, each with its source.
type checker struct {
	gate     Gate
	root     *yaml.Node
	from     sources
	owners   map[*yaml.Node]*configDocument
	problems []Problem

	// ticketsOff is true at gate 3 when jira.enabled is false; the rule walk
	// then reports every ticket condition.
	ticketsOff bool
}

// add records a problem at path. Its source is the first of path and the
// fallback paths that has one, so a missing value can point at the key that
// made it required.
func (c *checker) add(path, message string, fallbacks ...string) {
	problem := Problem{Path: path, Message: message}

	for _, candidate := range append([]string{path}, fallbacks...) {
		if source, line, ok := c.sourceOf(candidate); ok {
			problem.Source, problem.Line = source, line

			break
		}
	}

	c.problems = append(c.problems, problem)
}

// addAt records a problem at path, on the line of node when a config file
// holds it: a key's own line rather than its value's, which differ for a
// block-style list. A node an override added falls back to add.
func (c *checker) addAt(node *yaml.Node, path, message string, fallbacks ...string) {
	document, ok := c.owners[node]
	if !ok {
		c.add(path, message, fallbacks...)

		return
	}

	c.problems = append(c.problems, Problem{Path: path, Source: document.Path, Line: node.Line, Message: message})
}

// sourceOf says where the value at path came from: the file that holds its
// node, or else the last override that set it or a key above it.
func (c *checker) sourceOf(path string) (source string, line int, ok bool) {
	if node := nodeAt(c.root, path); node != nil {
		if document, found := c.owners[node]; found {
			return document.Path, node.Line, true
		}
	}

	for _, override := range c.from.overrides {
		if override.Path == path || strings.HasPrefix(path, override.Path+".") ||
			strings.HasPrefix(path, override.Path+"[") {
			source, ok = override.Source, true // keep looking: a later override wins
		}
	}

	return source, 0, ok
}

// patterns checks that the two Jira ticket-key regexes compile. The routing
// regexes are checked by the rule walk.
func (c *checker) patterns(config Config) {
	if literal := config.Jira.CommitSubjectRegex; literal != "" {
		c.pattern("jira.commit_subject_regex", literal)
	}

	if literal := config.Jira.CommitBodyRegex; literal != "" {
		c.pattern("jira.commit_body_regex", literal)
	}
}

// pattern checks one regex literal.
func (c *checker) pattern(path, literal string) {
	if _, err := compileRegex(literal); err != nil {
		c.add(path, err.Error())
	}
}

// compileRegex compiles one regex literal, or returns why it cannot be used.
// An empty pattern is rejected too: it matches every commit, which is never
// what a condition means.
func compileRegex(literal string) (*regexp.Regexp, error) {
	re, err := routing.ParseRegex(literal)
	if err != nil {
		return nil, err
	}

	if strings.HasPrefix(literal, "//") {
		return nil, fmt.Errorf("regex %q has an empty pattern, which matches everything", literal)
	}

	return re, nil
}

// markdownTemplate checks that markdown.template is set and parses. Another
// layer's template replaces the default one whole, so an empty one would
// render empty notes. A file problem points at the template's own line in the
// file: block-scalar text (`template: |`) starts on the line after the key.
func (c *checker) markdownTemplate(text string) {
	const path = "markdown.template"

	if text == "" {
		c.add(path, "must not be empty; remove the key to use the built-in template", "markdown")

		return
	}

	_, err := markdown.ParseTemplate(text)
	if err == nil {
		return
	}

	c.add(path, err.Error())

	var templateErr *markdown.TemplateError
	if !errors.As(err, &templateErr) {
		return
	}

	// add found the key's line; move it to the template's own line.
	problem := &c.problems[len(c.problems)-1]

	node := nodeAt(c.root, path)
	if problem.Line > 0 && node != nil && node.Style&(yaml.LiteralStyle|yaml.FoldedStyle) != 0 {
		problem.Line = node.Line + templateErr.Line
	}
}

// required runs the gate-3 checks: the values a run needs, and the rules that
// depend on jira.enabled, which is often set only in the local file or env.
func (c *checker) required(config Config) {
	jira := config.Jira

	c.missingTicketsCheck(config)

	if !jira.Enabled {
		c.jiraOff(config)

		return
	}

	if parsed, err := url.Parse(jira.BaseURL); err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") ||
		parsed.Host == "" {
		c.add("jira.base_url", "required when jira.enabled is true: an http(s) URL such as https://acme.atlassian.net",
			"jira.enabled")
	}

	if jira.CommitSubjectRegex == "" {
		c.add("jira.commit_subject_regex", "required when jira.enabled is true", "jira.enabled")
	}

	if jira.Email == "" {
		c.add("jira.email", "required when jira.enabled is true", "jira.enabled")
	} else if address, err := mail.ParseAddress(jira.Email); err != nil || address.Address != jira.Email {
		c.add("jira.email", "must be a single email address", "jira.enabled")
	}

	if jira.Token == "" {
		c.add("jira.token", "required when jira.enabled is true", "jira.enabled")
	}
}

// jiraOff reports the jira_markdown_links preprocessor while Jira is off. The
// rule walk reports the ticket conditions.
func (c *checker) jiraOff(config Config) {
	for i, preprocessor := range config.Preprocessors {
		if preprocessor == PreprocessorJiraLinks {
			c.add(fmt.Sprintf("preprocessors[%d]", i),
				"jira_markdown_links needs Jira; set jira.enabled to true or remove it", "jira.enabled")
		}
	}
}

// jiraFieldSources records where each jira.fields entry was set. The entries are
// not checked here: a problem with one only blanks that field, so the Jira
// adapter warns about it rather than the config failing.
func (c *checker) jiraFieldSources(fields []JiraField) {
	for i := range fields {
		source, line, ok := c.sourceOf(fmt.Sprintf("jira.fields[%d]", i))

		switch {
		case ok && line > 0:
			fields[i].Source = source + ":" + strconv.Itoa(line)
		case ok:
			fields[i].Source = source
		}
	}
}

// preprocessors checks that every listed preprocessor exists.
func (c *checker) preprocessors(config Config) {
	for i, preprocessor := range config.Preprocessors {
		if preprocessor != PreprocessorGithubLinks && preprocessor != PreprocessorJiraLinks {
			c.add(fmt.Sprintf("preprocessors[%d]", i), fmt.Sprintf(
				"unknown preprocessor %q (want %s or %s)", preprocessor, PreprocessorGithubLinks, PreprocessorJiraLinks))
		}
	}
}

// failOn checks that every fail_on value is a known check.
func (c *checker) failOn(config Config) {
	for i, check := range config.FailOn {
		if check != FailOnMissingTickets && check != FailOnUngrouped {
			c.add(fmt.Sprintf("fail_on[%d]", i), fmt.Sprintf(
				"unknown fail_on check %q (want %s or %s)", check, FailOnMissingTickets, FailOnUngrouped))
		}
	}
}

// missingTicketsCheck reports fail_on: missing_tickets when it can never fire:
// only the Jira filter names tickets that may be missing, so it needs Jira on
// and jira.filter.jql set.
func (c *checker) missingTicketsCheck(config Config) {
	for i, check := range config.FailOn {
		if check != FailOnMissingTickets {
			continue
		}

		path := fmt.Sprintf("fail_on[%d]", i)

		switch {
		case !config.Jira.Enabled:
			c.add(path, "missing_tickets needs Jira; set jira.enabled to true or remove it", "jira.enabled")
		case config.Jira.Filter.JQL == "":
			c.add(path, "missing_tickets needs jira.filter.jql, the query that names the release's tickets",
				"jira.filter.jql")
		}
	}
}
