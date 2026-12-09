package config

import (
	"gopkg.in/yaml.v3"
)

// Project names one Jira project and fixes its place in the output order. In
// YAML it is a one-entry map from project key to display name: `- FE: Consumer`.
type Project struct {
	Key  string
	Name string
}

// UnmarshalYAML reads the one-entry `KEY: Name` map form of a project.
func (p *Project) UnmarshalYAML(node *yaml.Node) error {
	if node.Kind != yaml.MappingNode || len(node.Content) != 2 || node.Content[1].Kind != yaml.ScalarNode {
		return shapeError(node, "a project must be one `KEY: Name` entry")
	}

	p.Key = node.Content[0].Value
	p.Name = node.Content[1].Value

	return nil
}
