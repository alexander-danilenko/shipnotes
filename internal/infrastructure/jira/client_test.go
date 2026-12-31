package jira

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/alexander-danilenko/shipnotes/internal/domain/issue"
	"github.com/alexander-danilenko/shipnotes/internal/infrastructure/terminal"
)

// newTestClient builds a Client pointed at a test server.
func newTestClient(serverURL string) *Client {
	return New(serverURL, "ci@example.com", "token", nil, terminal.New(io.Discard))
}

func TestLoadByKeysEmpty(t *testing.T) {
	// With no keys, the client must not make any request at all.
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Error("no HTTP request should be made for an empty key list")
	}))
	defer server.Close()

	issues, err := newTestClient(server.URL).LoadByKeys(context.Background(), nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(issues) != 0 {
		t.Errorf("expected no issues, got %d", len(issues))
	}
}

func TestLoadByKeysMapsFields(t *testing.T) {
	// A single issue with a status maps onto the clean domain entity.
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(t, w, searchResponse{Issues: []apiIssue{
			{Key: "PROJ-1", Fields: apiFields{Summary: "Login", Status: &apiStatus{Name: "Done"}}},
			{Key: "PROJ-2", Fields: apiFields{Summary: "No status"}}, // missing status -> ""
		}})
	}))
	defer server.Close()

	issues, err := newTestClient(server.URL).LoadByKeys(context.Background(), []string{"PROJ-1", "PROJ-2"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	want := []issue.Issue{
		{Key: "PROJ-1", Title: "Login", Status: "Done"},
		{Key: "PROJ-2", Title: "No status", Status: ""},
	}
	for i, w := range want {
		if !reflect.DeepEqual(issues[i], w) {
			t.Errorf("issue %d: got %+v, want %+v", i, issues[i], w)
		}
	}
}

func TestLoadByKeysMapsProjectAndCreated(t *testing.T) {
	// The project and the creation date place a ticket in the notes. An
	// unreadable date becomes the zero time instead of failing the run.
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(t, w, searchResponse{Issues: []apiIssue{
			{Key: "FE-1", Fields: apiFields{
				Project: &apiProject{Key: "FE", Name: "Frontend"},
				Created: "2024-01-15T10:30:00.000+0200",
			}},
			{Key: "FE-2", Fields: apiFields{Created: "yesterday"}},
		}})
	}))
	defer server.Close()

	issues, err := newTestClient(server.URL).LoadByKeys(context.Background(), []string{"FE-1", "FE-2"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	want := time.Date(2024, 1, 15, 8, 30, 0, 0, time.UTC)
	if got := issues[0]; got.Project != "FE" || got.ProjectName != "Frontend" || !got.Created.Equal(want) {
		t.Errorf("FE-1: got %+v, want project FE / Frontend created %v", got, want)
	}

	if got := issues[1]; got.Project != "" || !got.Created.IsZero() {
		t.Errorf("FE-2: got %+v, want no project and a zero creation date", got)
	}
}

func TestLoadByKeysPaginates(t *testing.T) {
	// First page hands back a nextPageToken; second page clears it. The client
	// must follow the token and concatenate both pages.
	var requests int

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++

		w.Header().Set("Content-Type", "application/json")

		if r.URL.Query().Get("nextPageToken") == "" {
			writeJSON(t, w, searchResponse{
				Issues:        []apiIssue{{Key: "PROJ-1"}, {Key: "PROJ-2"}},
				NextPageToken: "page-2",
			})

			return
		}

		writeJSON(t, w, searchResponse{Issues: []apiIssue{{Key: "PROJ-3"}}})
	}))
	defer server.Close()

	issues, err := newTestClient(server.URL).LoadByKeys(context.Background(), []string{"PROJ-1", "PROJ-2", "PROJ-3"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if requests != 2 {
		t.Errorf("expected 2 paged requests, got %d", requests)
	}

	if got := keys(issues); strings.Join(got, ",") != "PROJ-1,PROJ-2,PROJ-3" {
		t.Errorf("issues: got %v, want [PROJ-1 PROJ-2 PROJ-3]", got)
	}
}

func TestLoadByKeysSplitsIntoBatches(t *testing.T) {
	// 51 keys exceed the batch size of 50, so the client must issue two batch
	// requests (each a fresh, single-page search).
	var requests int

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests++

		writeJSON(t, w, searchResponse{Issues: []apiIssue{{Key: "X-1"}}})
	}))
	defer server.Close()

	manyKeys := make([]string, 51)
	for i := range manyKeys {
		manyKeys[i] = "X-1"
	}

	if _, err := newTestClient(server.URL).LoadByKeys(context.Background(), manyKeys); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if requests != 2 {
		t.Errorf("expected 2 batch requests for 51 keys, got %d", requests)
	}
}

func TestLoadByKeysAPIError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, `{"errorMessages":["boom"]}`, http.StatusUnauthorized)
	}))
	defer server.Close()

	_, err := newTestClient(server.URL).LoadByKeys(context.Background(), []string{"PROJ-1"})

	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("expected *APIError, got %T (%v)", err, err)
	}

	if apiErr.Status != http.StatusUnauthorized {
		t.Errorf("status: got %d, want 401", apiErr.Status)
	}

	// The auth troubleshooting message must name the variables the tool actually
	// reads, so users can fix their credentials.
	message := apiErr.Error()
	for _, name := range []string{"SHIPNOTES_JIRA_EMAIL", "SHIPNOTES_JIRA_TOKEN"} {
		if !strings.Contains(message, name) {
			t.Errorf("auth error message should mention %q, got:\n%s", name, message)
		}
	}
}

func TestLoadByKeysMalformedJSON(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "this is not json")
	}))
	defer server.Close()

	_, err := newTestClient(server.URL).LoadByKeys(context.Background(), []string{"PROJ-1"})

	if _, ok := errors.AsType[*NetworkError](err); !ok {
		t.Fatalf("expected *NetworkError for bad JSON, got %T (%v)", err, err)
	}
}

func TestLoadByKeysUnreachableServer(t *testing.T) {
	server := httptest.NewServer(http.NotFoundHandler())
	server.Close() // nothing listens on the address any more

	_, err := newTestClient(server.URL).LoadByKeys(context.Background(), []string{"PROJ-1"})

	networkErr, ok := errors.AsType[*NetworkError](err)
	if !ok {
		t.Fatalf("expected *NetworkError, got %T (%v)", err, err)
	}

	if _, ok := errors.AsType[*net.OpError](err); !ok {
		t.Errorf("the error should wrap its network cause, got %v", networkErr.Cause)
	}

	message := networkErr.Error()
	for _, want := range []string{
		"Failed to connect to Jira API at " + server.URL,
		"Error: " + networkErr.Cause.Error(),
		"Verify DNS resolution for: 127.0.0.1",
	} {
		if !strings.Contains(message, want) {
			t.Errorf("network error should contain %q, got:\n%s", want, message)
		}
	}
}

func TestSearchByJQLEmptyQuery(t *testing.T) {
	// A blank query must not reach Jira at all.
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Error("no HTTP request should be made for an empty JQL query")
	}))
	defer server.Close()

	keys, err := newTestClient(server.URL).SearchByJQL(context.Background(), "   ")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(keys) != 0 {
		t.Errorf("expected no keys, got %d", len(keys))
	}
}

func TestSearchByJQLReturnsKeys(t *testing.T) {
	// The user's JQL must be sent verbatim, and the matching issue keys returned
	// (following pagination, like the key-lookup path).
	var gotJQL string

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotJQL = r.URL.Query().Get("jql")

		if r.URL.Query().Get("nextPageToken") == "" {
			writeJSON(t, w, searchResponse{
				Issues:        []apiIssue{{Key: "PROJ-1"}, {Key: "PROJ-2"}},
				NextPageToken: "page-2",
			})

			return
		}

		writeJSON(t, w, searchResponse{Issues: []apiIssue{{Key: "PROJ-3"}}})
	}))
	defer server.Close()

	keys, err := newTestClient(server.URL).SearchByJQL(context.Background(), "project = PROJ AND fixVersion = earliestUnreleasedVersion(PROJ)")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if gotJQL != "project = PROJ AND fixVersion = earliestUnreleasedVersion(PROJ)" {
		t.Errorf("jql sent: got %q, want the query verbatim", gotJQL)
	}

	if strings.Join(keys, ",") != "PROJ-1,PROJ-2,PROJ-3" {
		t.Errorf("keys: got %v, want [PROJ-1 PROJ-2 PROJ-3]", keys)
	}
}

func TestSearchByJQLAPIErrorNamesQuery(t *testing.T) {
	// A failed JQL search has no pre-known keys, so the error must surface the
	// query instead, to point at the likely cause (e.g. invalid JQL). A 400 must
	// also relay Jira's own explanation and give JQL-specific guidance rather than
	// the generic credential advice.
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, `{"errorMessages":["Error in the JQL Query: unknown field 'nope'"]}`, http.StatusBadRequest)
	}))
	defer server.Close()

	_, err := newTestClient(server.URL).SearchByJQL(context.Background(), "project = NOPE")

	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatalf("expected *APIError, got %T (%v)", err, err)
	}

	message := apiErr.Error()

	if !strings.Contains(message, "JQL query: project = NOPE") {
		t.Errorf("error should name the JQL query, got:\n%s", message)
	}

	if !strings.Contains(message, "Error in the JQL Query: unknown field 'nope'") {
		t.Errorf("error should relay Jira's own message, got:\n%s", message)
	}

	if !strings.Contains(message, "The JQL query has a syntax error") {
		t.Errorf("a 400 should give JQL-specific guidance, got:\n%s", message)
	}

	if strings.Contains(message, "Invalid JIRA credentials") {
		t.Errorf("a 400 should not give credential guidance, got:\n%s", message)
	}
}

// recordingReporter captures the messages sent to each Reporter method, so a
// test can assert which kind of message (warning, success, ...) was emitted.
type recordingReporter struct {
	statuses  []string
	warns     []string
	successes []string
}

func (r *recordingReporter) Status(message string)  { r.statuses = append(r.statuses, message) }
func (r *recordingReporter) Success(message string) { r.successes = append(r.successes, message) }
func (r *recordingReporter) Failure(string)         {}
func (r *recordingReporter) Warn(message string)    { r.warns = append(r.warns, message) }
func (r *recordingReporter) Dim(string)             {}

// pagedServer answers the first search with two issues and a page token, and
// the next one with a third issue and no token.
func pagedServer(t *testing.T) *httptest.Server {
	t.Helper()

	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("nextPageToken") == "" {
			writeJSON(t, w, searchResponse{Issues: []apiIssue{{Key: "PROJ-1"}, {Key: "PROJ-2"}}, NextPageToken: "page-2"})

			return
		}

		writeJSON(t, w, searchResponse{Issues: []apiIssue{{Key: "PROJ-3"}}})
	}))
}

func TestSearchByJQLReportsPages(t *testing.T) {
	server := pagedServer(t)
	defer server.Close()

	reporter := &recordingReporter{}

	if _, err := New(server.URL, "ci@example.com", "token", nil, reporter).SearchByJQL(context.Background(), "x"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	want := []string{"Searching Jira issues by JQL, in pages of up to 50...", "Page 2 (2 issues found so far)..."}
	if strings.Join(reporter.statuses, "|") != strings.Join(want, "|") {
		t.Errorf("statuses = %q, want %q", reporter.statuses, want)
	}

	if want := "✓ Found 3 Jira issue(s) matching the JQL query in 2 pages"; strings.Join(reporter.successes, "|") != want {
		t.Errorf("successes = %q, want %q", reporter.successes, want)
	}
}

func TestLoadByKeysReportsBatches(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(t, w, searchResponse{Issues: []apiIssue{{Key: "PROJ-1"}}})
	}))
	defer server.Close()

	keys := make([]string, 51) // one more than a batch holds
	for i := range keys {
		keys[i] = fmt.Sprintf("PROJ-%d", i+1)
	}

	reporter := &recordingReporter{}

	if _, err := New(server.URL, "ci@example.com", "token", nil, reporter).LoadByKeys(context.Background(), keys); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	want := []string{
		"Loading 51 Jira issues in 2 batches of up to 50 keys...",
		"Batch 1/2: 50 keys (0 issues loaded so far)...",
		"Batch 2/2: 1 key (1 issue loaded so far)...",
	}
	if strings.Join(reporter.statuses, "|") != strings.Join(want, "|") {
		t.Errorf("statuses = %q, want %q", reporter.statuses, want)
	}

	if want := "✓ Loaded 2 Jira issues in 2 batches"; strings.Join(reporter.successes, "|") != want {
		t.Errorf("successes = %q, want %q", reporter.successes, want)
	}
}

func TestSearchByJQLNoMatchesWarns(t *testing.T) {
	// A query that matches nothing is reported as a warning (not a success), since
	// the run then treats every ticket as outside the release.
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(t, w, searchResponse{Issues: nil})
	}))
	defer server.Close()

	reporter := &recordingReporter{}
	client := New(server.URL, "ci@example.com", "token", nil, reporter)

	keys, err := client.SearchByJQL(context.Background(), "project = EMPTY")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(keys) != 0 {
		t.Errorf("keys: got %v, want empty", keys)
	}

	if len(reporter.warns) == 0 {
		t.Fatalf("expected a warning when the query matched nothing, got none")
	}

	if len(reporter.successes) != 0 {
		t.Errorf("a no-match search should not report success, got: %v", reporter.successes)
	}

	if !strings.Contains(strings.Join(reporter.warns, "\n"), "matched no issues") {
		t.Errorf("warning should explain no issues matched, got: %v", reporter.warns)
	}

	// What an empty result means for the notes is the builder's to say.
	if strings.Contains(strings.Join(reporter.warns, "\n"), "match_filter") {
		t.Errorf("the Jira client should not name output fields, got: %v", reporter.warns)
	}
}

func TestLoadByKeysWarnsWhenNothingLoads(t *testing.T) {
	// Keys were asked for but Jira returned none of them: usually a credential
	// mismatch, since Jira hides issues the account cannot see.
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(t, w, searchResponse{Issues: nil})
	}))
	defer server.Close()

	reporter := &recordingReporter{}

	if _, err := New(server.URL, "ci@example.com", "token", nil, reporter).LoadByKeys(context.Background(), []string{"FE-1", "FE-2"}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	warnings := strings.Join(reporter.warns, "\n")
	for _, want := range []string{"credentials", "FE-1, FE-2"} {
		if !strings.Contains(warnings, want) {
			t.Errorf("warnings should mention %q, got: %v", want, reporter.warns)
		}
	}
}

func TestAPIErrorGuidanceByStatus(t *testing.T) {
	cases := []struct {
		name   string
		status int
		want   string
	}{
		{"bad request", http.StatusBadRequest, "The JQL query has a syntax error"},
		{"unauthorized", http.StatusUnauthorized, "Invalid JIRA credentials"},
		{"forbidden", http.StatusForbidden, "lacks permission"},
		{"not found", http.StatusNotFound, "Jira base URL is incorrect"},
		{"rate limited", http.StatusTooManyRequests, "rate limited"},
		{"any other status", http.StatusInternalServerError, "Check JIRA status page for service outages"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := &APIError{Status: tc.status, StatusText: http.StatusText(tc.status)}
			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("status %d guidance should contain %q, got:\n%s", tc.status, tc.want, err.Error())
			}
		})
	}
}

func TestAPIErrorShortensLongKeyList(t *testing.T) {
	cases := []struct {
		name string
		keys []string
		want string
	}{
		{"five keys", []string{"P-1", "P-2", "P-3", "P-4", "P-5"}, "Issue keys requested: P-1, P-2, P-3, P-4, P-5\n"},
		{
			"seven keys",
			[]string{"P-1", "P-2", "P-3", "P-4", "P-5", "P-6", "P-7"},
			"Issue keys requested: P-1, P-2, P-3, P-4, P-5 (and 2 more)\n",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := &APIError{Status: http.StatusNotFound, IssueKeys: tc.keys}
			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("error should contain %q, got:\n%s", tc.want, err.Error())
			}
		})
	}
}

func TestBuildKeyInJQL(t *testing.T) {
	got := buildKeyInJQL([]string{"PROJ-1", "AB-2"})

	want := `key IN ("PROJ-1","AB-2")`
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// A key containing a quote or backslash must be escaped so it cannot break out
// of its JQL string literal and alter the query.
func TestBuildKeyInJQLEscapes(t *testing.T) {
	got := buildKeyInJQL([]string{`a"b`, `c\d`})

	want := `key IN ("a\"b","c\\d")`
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestSearchParams(t *testing.T) {
	client := newTestClient("https://acme.atlassian.net")

	first := client.searchParams(`key IN ("PROJ-1")`, "")
	if first.Has("nextPageToken") {
		t.Errorf("first page should not carry a page token: %v", first)
	}

	if got := first.Get("fields"); got != "summary,status,created,project" {
		t.Errorf("fields = %q, want only summary,status,created,project", got)
	}

	next := client.searchParams(`key IN ("PROJ-1")`, "tok")
	if next.Get("nextPageToken") != "tok" {
		t.Errorf("expected page token in params: %v", next)
	}
}

func TestChunk(t *testing.T) {
	got := chunk([]int{1, 2, 3, 4, 5}, 2)
	if len(got) != 3 || len(got[0]) != 2 || len(got[2]) != 1 {
		t.Errorf("unexpected chunking: %v", got)
	}

	if chunk([]int{}, 2) != nil {
		t.Error("empty input should chunk to nil")
	}
}

// --- small test helpers ---

func writeJSON(t *testing.T, w http.ResponseWriter, body any) {
	t.Helper()

	if err := json.NewEncoder(w).Encode(body); err != nil {
		t.Fatalf("encode response: %v", err)
	}
}

func keys(issues []issue.Issue) []string {
	out := make([]string, len(issues))
	for i, found := range issues {
		out[i] = found.Key
	}

	return out
}
