package cli

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/alexander-danilenko/shipnotes/internal/domain/notes"
)

const (
	jiraFilter = "project = FE AND fixVersion = 2.0"
	jiraEmail  = "ci@example.com"
	jiraToken  = "s3cret-token"
)

// jiraConfig turns on every Jira setting that reaches the notes. The base URL
// and the credentials come from the environment.
const jiraConfig = testConfig + `preprocessors: [jira_markdown_links]
jira:
  enabled: true
  commit_subject_regex: /^[A-Z]+-[0-9]+/
  commit_body_regex: /refs ([A-Z]+-[0-9]+)/
  filter:
    jql: ` + jiraFilter + `
  projects:
    - FE: Storefront
  fields:
    - team: Team
`

// jiraServer is a Jira site with the tickets FE-1, FE-2 and OPS-7. The filter
// returns FE-1 and FE-2. requests holds the query of every search, and the path
// of every other request, in order.
func jiraServer(t *testing.T) (baseURL string, requests *[]string) {
	t.Helper()

	requests = new([]string)
	tickets := map[string]string{
		"FE-1": `{"key":"FE-1","fields":{"summary":"Login","status":{"name":"Done"},` +
			`"project":{"key":"FE","name":"Frontend"},"created":"2026-01-02T09:00:00.000+0000","customfield_7":"Core"}}`,
		"FE-2": `{"key":"FE-2","fields":{"summary":"Logout","status":{"name":"To Do"},` +
			`"project":{"key":"FE","name":"Frontend"},"created":"2026-01-01T09:00:00.000+0000"}}`,
		"OPS-7": `{"key":"OPS-7","fields":{"summary":"Deploy","status":{"name":"Done"},` +
			`"project":{"key":"OPS","name":"Operations"},"created":"2026-01-03T09:00:00.000+0000"}}`,
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if email, token, _ := r.BasicAuth(); email != jiraEmail || token != jiraToken {
			http.Error(w, "wrong credentials", http.StatusUnauthorized)

			return
		}

		if r.URL.Path == "/rest/api/3/field" {
			*requests = append(*requests, r.URL.Path)
			_, _ = w.Write([]byte(`[{"id":"customfield_7","name":"Team"}]`))

			return
		}

		jql := r.URL.Query().Get("jql")
		*requests = append(*requests, jql)

		var found []string

		for _, key := range []string{"FE-1", "FE-2", "OPS-7"} {
			if strings.Contains(jql, `"`+key+`"`) || jql == jiraFilter && strings.HasPrefix(key, "FE-") {
				found = append(found, tickets[key])
			}
		}

		_, _ = w.Write([]byte(`{"issues":[` + strings.Join(found, ",") + `]}`))
	}))
	t.Cleanup(server.Close)

	return server.URL, requests
}

// runWithJira runs shipnotes with jiraConfig against a jiraServer, on a range
// with one commit that names FE-1 and OPS-7. It returns the JSON output, the
// server's address and the requests it got.
func runWithJira(t *testing.T, flags ...string) (model notes.ReleaseNotes, baseURL string, requests []string) {
	t.Helper()

	repoDir := releaseRepo(t)
	gitRun(t, repoDir, "commit", "--quiet", "--allow-empty", "-m", "FE-1: login", "-m", "refs OPS-7")

	baseURL, received := jiraServer(t)

	writeConfigFiles(t, repoDir, map[string]string{".shipnotes.yml": jiraConfig})
	t.Setenv("SHIPNOTES_JIRA_BASE_URL", baseURL)
	t.Setenv("SHIPNOTES_JIRA_EMAIL", jiraEmail)
	t.Setenv("SHIPNOTES_JIRA_TOKEN", jiraToken)

	code, stdout, stderr := runStreams(append([]string{"--repo-dir", repoDir, "--format=json", "-o", "-"}, flags...)...)
	if code != exitOK {
		t.Fatalf("exit code = %d; stderr:\n%s", code, stderr)
	}

	if err := json.Unmarshal([]byte(stdout), &model); err != nil {
		t.Fatalf("stdout is not valid JSON: %v", err)
	}

	return model, baseURL, *received
}

// A run with Jira on searches the filter, loads the tickets of the commits and
// of the filter, and writes every Jira setting into the notes.
func TestRunWithJira(t *testing.T) {
	model, baseURL, requests := runWithJira(t)

	want := []string{"/rest/api/3/field", jiraFilter, `key IN ("FE-1","OPS-7","FE-2")`}
	if !slices.Equal(requests, want) {
		t.Errorf("requests = %q, want %q", requests, want)
	}

	if model.Run.JiraFilterJQL != jiraFilter {
		t.Errorf("run.jira_filter_jql = %q, want %q", model.Run.JiraFilterJQL, jiraFilter)
	}

	login := model.Commits[model.CommitsOrder[len(model.CommitsOrder)-1]]
	if want := []string{"FE-1", "OPS-7"}; !slices.Equal(login.Tickets, want) {
		t.Errorf("tickets of the commit = %q, want %q", login.Tickets, want)
	}

	if want := "[FE-1](" + baseURL + "/browse/FE-1): login"; login.Topic != want {
		t.Errorf("topic = %q, want %q", login.Topic, want)
	}

	tests := []struct {
		key, title, status, project, team string
		matchFilter, missing              bool
	}{
		{key: "FE-1", title: "Login", status: "Done", project: "FE", team: "Core", matchFilter: true},
		{key: "FE-2", title: "Logout", status: "To Do", project: "FE", matchFilter: true, missing: true},
		{key: "OPS-7", title: "Deploy", status: "Done", project: "OPS"},
	}

	for _, test := range tests {
		ticket := model.Tickets[test.key]
		if ticket.Title != test.title || ticket.Status != test.status || ticket.Project != test.project ||
			ticket.MatchFilter != test.matchFilter || ticket.MissingInRange != test.missing {
			t.Errorf("tickets.%s = %+v, want %+v", test.key, ticket, test)
		}

		if want := baseURL + "/browse/" + test.key; ticket.URL != want {
			t.Errorf("tickets.%s.url = %q, want %q", test.key, ticket.URL, want)
		}

		if team, ok := ticket.Fields["team"]; !ok || team != test.team {
			t.Errorf("tickets.%s.fields = %v, want team %q", test.key, ticket.Fields, test.team)
		}
	}

	if want := []string{"FE-2"}; !slices.Equal(model.MissingTickets, want) {
		t.Errorf("missing_tickets = %q, want %q", model.MissingTickets, want)
	}

	if want := []string{"team"}; !slices.Equal(model.TicketFieldsOrder, want) {
		t.Errorf("ticket_fields_order = %q, want %q", model.TicketFieldsOrder, want)
	}

	// The configured name wins over the name that Jira returned.
	if got := model.Projects["FE"].Title; got != "Storefront" {
		t.Errorf("projects.FE.title = %q, want Storefront", got)
	}
}

// With Jira off the rest of the jira section has no effect, and the site gets
// no request.
func TestRunWithJiraOffMakesNoRequest(t *testing.T) {
	model, _, requests := runWithJira(t, "--jira.enabled=false", "--preprocessors=[]")

	if len(requests) != 0 {
		t.Errorf("requests = %q, want none", requests)
	}

	if model.Run.JiraFilterJQL != "" || len(model.Tickets) != 0 || len(model.TicketFieldsOrder) != 0 {
		t.Errorf("run = %+v, tickets = %v, ticket_fields_order = %q, want no Jira data",
			model.Run, model.Tickets, model.TicketFieldsOrder)
	}
}
