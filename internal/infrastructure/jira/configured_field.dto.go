package jira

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
