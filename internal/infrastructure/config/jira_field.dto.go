package config

import (
	"gopkg.in/yaml.v3"
)

// JiraField is one Jira field to load onto every ticket. In YAML it is a
// one-entry map from the alias a template uses to a Jira field ID or exact
// field name: `- flagged: customfield_10002`.
type JiraField struct {
	// Alias is the key the field has in the notes: `$ticket.fields.<alias>`.
	Alias string
	// Field is a Jira field ID (`customfield_10002`, `labels`) or an exact field name (`Flagged`).
	Field string
	// Source says where the entry was set, such as `.shipnotes.yml:12` or
	// `flag --jira.fields`, so a warning about it can point there. It is filled
	// in at validation, not read from YAML.
	Source string
}

// UnmarshalYAML reads the one-entry `alias: field` map form of a Jira field.
func (f *JiraField) UnmarshalYAML(node *yaml.Node) error {
	if node.Kind != yaml.MappingNode || len(node.Content) != 2 || node.Content[1].Kind != yaml.ScalarNode {
		return shapeError(node, "a Jira field must be one `alias: field` entry")
	}

	f.Alias = node.Content[0].Value
	f.Field = node.Content[1].Value

	return nil
}
