package jira

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

// fieldServer is a fake Jira that lists a few fields, two of them sharing a
// name, and answers every search with one issue carrying the custom fields.
// It records the fields parameter of each search and counts field-list calls.
type fieldServer struct {
	*httptest.Server

	fieldListCalls int
	searchFields   []string
}

func newFieldServer(t *testing.T) *fieldServer {
	t.Helper()

	server := &fieldServer{}
	server.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == fieldListPath {
			server.fieldListCalls++

			writeJSON(t, w, []apiField{
				{ID: "summary", Name: "Summary"},
				{ID: "customfield_10002", Name: "Flagged"},
				{ID: "customfield_10100", Name: "Department"},
				{ID: "customfield_10233", Name: "Department"},
				{ID: "customfield_10300", Name: "Criteria"},
			})

			return
		}

		server.searchFields = append(server.searchFields, r.URL.Query().Get("fields"))
		_, _ = io.WriteString(w, `{"issues":[{"key":"PROJ-1","fields":{
			"summary":"Login",
			"customfield_10002":[{"self":"https://x","value":"Impediment","id":"10000"}],
			"customfield_10300":{"type":"doc","version":1,"content":[]}
		}}]}`)
	}))

	return server
}

func TestLoadByKeysLoadsConfiguredFields(t *testing.T) {
	server := newFieldServer(t)
	defer server.Close()

	reporter := &recordingReporter{}
	client := New(server.URL, "ci@example.com", "token", []ConfiguredField{
		{Alias: "flagged", Field: "Flagged", Source: ".shipnotes.yml:12"},           // by name
		{Alias: "flag_id", Field: "customfield_10002", Source: ".shipnotes.yml:13"}, // by ID
		{Alias: "flaged", Field: "Flaged", Source: ".shipnotes.yml:14"},
		{Alias: "department", Field: "Department", Source: ".shipnotes.yml:15"},
		{Alias: "criteria", Field: "Criteria", Source: ".shipnotes.yml:16"},
		{Alias: "fix-version", Field: "fixVersions", Source: ".shipnotes.yml:17"},
		{Alias: "flagged", Field: "labels", Source: ".shipnotes.yml:18"},
	}, reporter)

	if got := client.FieldAliases(); !reflect.DeepEqual(got, []string{"flagged", "flag_id", "flaged", "department", "criteria"}) {
		t.Errorf("FieldAliases() = %q, want the skipped aliases left out", got)
	}

	issues, err := client.LoadByKeys(context.Background(), []string{"PROJ-1"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	wantFields := map[string]string{"flagged": "Impediment", "flag_id": "Impediment", "flaged": "", "department": "", "criteria": ""}
	if len(issues) != 1 || !reflect.DeepEqual(issues[0].Fields, wantFields) {
		t.Fatalf("issues = %+v, want fields %v", issues, wantFields)
	}

	if want := []string{"summary,status,created,project,customfield_10002,customfield_10300"}; !reflect.DeepEqual(
		server.searchFields, want) {
		t.Errorf("search fields = %q, want %q", server.searchFields, want)
	}

	wantWarns := []string{
		"⚠️  Some Jira fields could not be mapped; they are blank in the notes:",
		"   - fix-version (.shipnotes.yml:17): alias is not a template identifier (^[a-z][a-z0-9_]*$); skipped",
		"   - flagged (.shipnotes.yml:18): alias listed twice; the first entry is used",
		`   - flaged (.shipnotes.yml:14): no Jira field named "Flaged"`,
		"   - department (.shipnotes.yml:15): name matches customfield_10100, customfield_10233; use an ID",
		"   - criteria (.shipnotes.yml:16): rich-text (ADF) fields are not supported yet",
	}
	if !reflect.DeepEqual(reporter.warns, wantWarns) {
		t.Errorf("warnings =\n%s\nwant\n%s", strings.Join(reporter.warns, "\n"), strings.Join(wantWarns, "\n"))
	}
}

// The field list is fetched once per run, however many searches follow.
func TestFieldListIsFetchedOnce(t *testing.T) {
	server := newFieldServer(t)
	defer server.Close()

	client := New(server.URL, "ci@example.com", "token",
		[]ConfiguredField{{Alias: "flagged", Field: "customfield_10002"}}, &recordingReporter{})

	if _, err := client.SearchByJQL(context.Background(), "x"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if _, err := client.LoadByKeys(context.Background(), []string{"PROJ-1"}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if server.fieldListCalls != 1 {
		t.Errorf("field list calls = %d, want 1", server.fieldListCalls)
	}
}

// With no jira.fields, Jira's field list is never asked for and issues carry no fields.
func TestFieldListNotFetchedWithoutFields(t *testing.T) {
	server := newFieldServer(t)
	defer server.Close()

	issues, err := newTestClient(server.URL).LoadByKeys(context.Background(), []string{"PROJ-1"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if server.fieldListCalls != 0 || issues[0].Fields != nil {
		t.Errorf("field list calls = %d, fields = %v; want 0 and nil", server.fieldListCalls, issues[0].Fields)
	}
}

// A failed field-list request blanks every field with a warning, but never
// fails the run.
func TestFieldListFailureOnlyWarns(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == fieldListPath {
			w.WriteHeader(http.StatusForbidden)

			return
		}

		writeJSON(t, w, searchResponse{Issues: []apiIssue{{Key: "PROJ-1"}}})
	}))
	defer server.Close()

	reporter := &recordingReporter{}
	client := New(server.URL, "ci@example.com", "token", []ConfiguredField{{Alias: "flagged", Field: "Flagged"}}, reporter)

	issues, err := client.LoadByKeys(context.Background(), []string{"PROJ-1"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !reflect.DeepEqual(issues[0].Fields, map[string]string{"flagged": ""}) {
		t.Errorf("fields = %v, want flagged blank", issues[0].Fields)
	}

	want := "   - flagged: could not list Jira's fields: Jira API request failed with status 403 Forbidden"
	if len(reporter.warns) != 2 || reporter.warns[1] != want {
		t.Errorf("warnings = %q, want the header and %q", reporter.warns, want)
	}
}
