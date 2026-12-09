package config

// Filter limits the release to the tickets a JQL query returns. It runs when JQL
// is non-empty; there is no separate on/off switch. Tickets outside the result
// stay in the notes, marked as not matching; a `ticket_filter_match: false`
// routing rule routes their commits.
type Filter struct {
	JQL string `yaml:"jql"`
}
