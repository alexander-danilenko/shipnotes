package jira

// apiProject is the project an issue belongs to.
type apiProject struct {
	Key  string `json:"key"`
	Name string `json:"name"`
}
