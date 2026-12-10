package jira

// apiField is one entry of Jira's field list (GET /rest/api/3/field): a system
// or custom field's ID and display name. Names are not unique; IDs are.
type apiField struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}
