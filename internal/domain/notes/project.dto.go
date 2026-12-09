package notes

// Project is one Jira project that has tickets in the notes.
type Project struct {
	Key   string `json:"key"`
	Title string `json:"title"`
	// Tickets are the project's ticket keys, oldest ticket first.
	Tickets []string `json:"tickets"`
}
