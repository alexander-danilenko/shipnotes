package jira

// apiStatus is the workflow status of an issue (e.g. "Done").
type apiStatus struct {
	Name string `json:"name"`
}
