package jira

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"strings"
)

// This file holds the Client's work for jira.fields: checking the aliases,
// resolving each configured field to a Jira field ID, reading the values off
// each issue, and warning about every field that stays blank. Nothing here is
// ever fatal: a field that cannot be loaded is "" on every ticket.

// fieldListPath is the Jira REST endpoint that lists every system and custom field.
const fieldListPath = "/rest/api/3/field"

// aliasPattern is what an alias must look like to be read in a template as
// `ticket.fields.<alias>`.
var aliasPattern = regexp.MustCompile(`^[a-z][a-z0-9_]*$`)

// ConfiguredField is one Jira field the config asks for (jira.fields): the alias
// a template reads it by, the Jira field ID or exact name to load, and where the
// entry was set, so a warning about it can point there.
type ConfiguredField struct {
	// Alias is the key of the value on every ticket, such as "flagged".
	Alias string
	// Field is a Jira field ID ("customfield_10002", "labels") or an exact field name ("Flagged").
	Field string
	// Source is where the entry was set, such as ".shipnotes.yml:12"; "" when unknown.
	Source string
}

// fieldProblem is one jira.fields entry that is blank or skipped, and why.
type fieldProblem struct {
	field   ConfiguredField
	message string
}

// usableFields keeps the configured fields whose alias a template can use, in
// config order. An alias that is not a template identifier, or that repeats an
// earlier one, is skipped and reported.
func usableFields(configured []ConfiguredField) (usable []ConfiguredField, problems []fieldProblem) {
	seen := make(map[string]bool, len(configured))

	for _, field := range configured {
		switch {
		case !aliasPattern.MatchString(field.Alias):
			problems = append(problems, fieldProblem{field, fmt.Sprintf(
				"alias is not a template identifier (%s); skipped", aliasPattern)})
		case seen[field.Alias]:
			problems = append(problems, fieldProblem{field, "alias listed twice; the first entry is used"})
		default:
			seen[field.Alias] = true
			usable = append(usable, field)
		}
	}

	return usable, problems
}

// resolveFields looks every configured field up in Jira's field list once, by
// exact ID first, then by exact name. It asks Jira only when fields are
// configured, and only before the first search, which then requests the
// resolved IDs too.
func (c *Client) resolveFields(ctx context.Context) {
	if c.fieldsResolved || len(c.fields) == 0 {
		return
	}

	c.fieldsResolved = true

	known, err := c.listFields(ctx)
	if err != nil {
		reason, _, _ := strings.Cut(err.Error(), "\n")
		for _, field := range c.fields {
			c.addFieldProblem(field, "could not list Jira's fields: "+reason)
		}

		return
	}

	ids := make(map[string]bool, len(known))
	idsByName := make(map[string][]string, len(known))

	for _, field := range known {
		ids[field.ID] = true
		idsByName[field.Name] = append(idsByName[field.Name], field.ID)
	}

	for _, field := range c.fields {
		named := idsByName[field.Field]

		switch {
		case ids[field.Field]:
			c.fieldIDs[field.Alias] = field.Field
		case len(named) == 1:
			c.fieldIDs[field.Alias] = named[0]
		case len(named) == 0:
			c.addFieldProblem(field, fmt.Sprintf("no Jira field named %q", field.Field))
		default:
			c.addFieldProblem(field, "name matches "+strings.Join(named, ", ")+"; use an ID")
		}
	}
}

// listFields fetches Jira's list of every system and custom field.
func (c *Client) listFields(ctx context.Context) ([]apiField, error) {
	body, err := c.get(ctx, fieldListPath, nil)
	if err != nil {
		return nil, err
	}

	var fields []apiField
	if err := json.Unmarshal(body, &fields); err != nil {
		return nil, &NetworkError{BaseURL: c.baseURL, Cause: err}
	}

	return fields, nil
}

// searchFields is the search's fields parameter: the fields the notes always
// use, plus the resolved IDs of the configured fields.
func (c *Client) searchFields() string {
	fields := strings.Split(issueFields, ",")

	for _, field := range c.fields {
		if id, ok := c.fieldIDs[field.Alias]; ok && !slices.Contains(fields, id) {
			fields = append(fields, id)
		}
	}

	return strings.Join(fields, ",")
}

// ticketFields reads every configured field off one issue, by alias, as one
// readable string each. It returns nil when no field is configured. A value
// that cannot be read is "", and its field is reported once.
func (c *Client) ticketFields(raw apiFields) map[string]string {
	if len(c.fields) == 0 {
		return nil
	}

	values := make(map[string]string, len(c.fields))

	for _, field := range c.fields {
		id, ok := c.fieldIDs[field.Alias]
		if !ok {
			values[field.Alias] = ""

			continue
		}

		value, problem := fieldValue(raw.Raw[id])
		if problem != "" {
			c.addFieldProblem(field, problem)
		}

		values[field.Alias] = value
	}

	return values
}

// addFieldProblem records why a field is blank, once per alias per run.
func (c *Client) addFieldProblem(field ConfiguredField, message string) {
	if c.blankFields[field.Alias] {
		return
	}

	c.blankFields[field.Alias] = true
	c.fieldProblems = append(c.fieldProblems, fieldProblem{field, message})
}

// reportFieldProblems prints every field problem under one warning, one line
// per field with where it was set, then forgets them.
func (c *Client) reportFieldProblems() {
	if len(c.fieldProblems) == 0 {
		return
	}

	c.reporter.Warn("⚠️  Some Jira fields could not be mapped; they are blank in the notes:")

	for _, problem := range c.fieldProblems {
		name := problem.field.Alias
		if problem.field.Source != "" {
			name += " (" + problem.field.Source + ")"
		}

		c.reporter.Warn("   - " + name + ": " + problem.message)
	}

	c.fieldProblems = nil
}
