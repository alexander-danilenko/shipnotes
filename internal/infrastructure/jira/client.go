package jira

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/alexander-danilenko/shipnotes/internal/domain/issue"
	"github.com/alexander-danilenko/shipnotes/internal/domain/report"
)

const (
	// batchSize is how many issue keys we ask for at once. 50 is Jira's
	// practical limit for a single search.
	batchSize = 50
	// requestTimeout caps how long we wait for any single API call.
	requestTimeout = 30 * time.Second
	// searchPath is the Jira REST endpoint used to look issues up by key.
	searchPath = "/rest/api/3/search/jql"
	// issueFields lists the fields we ask Jira to return: only the ones the
	// notes use.
	issueFields = "summary,status,created,project"
	// createdLayout is the format of Jira's `created` timestamp.
	createdLayout = "2006-01-02T15:04:05.000-0700"
)

// Client fetches issues from Jira using Basic authentication (email + API
// token). It implements the domain's issue.Provider port.
type Client struct {
	baseURL    string
	email      string
	apiToken   string
	httpClient *http.Client
	reporter   report.Reporter
}

// New creates a Jira client. The base URL's trailing slash, if any, is removed
// so request URLs are built consistently.
func New(baseURL, email, apiToken string, reporter report.Reporter) *Client {
	return &Client{
		baseURL:    strings.TrimRight(baseURL, "/"),
		email:      email,
		apiToken:   apiToken,
		httpClient: &http.Client{Timeout: requestTimeout},
		reporter:   reporter,
	}
}

// searchResponse is the slice of Jira's response we care about. The /search/jql
// endpoint paginates with an opaque nextPageToken (it ignores the older startAt
// parameter), so that token is how we know whether more pages remain.
type searchResponse struct {
	Issues        []apiIssue `json:"issues"`
	NextPageToken string     `json:"nextPageToken"`
}

// LoadByKeys fetches every requested issue and maps it onto the domain issue
// entity, splitting the work into batches and following Jira's pagination within
// each batch.
func (c *Client) LoadByKeys(ctx context.Context, issueKeys []string) ([]issue.Issue, error) {
	if len(issueKeys) == 0 {
		return nil, nil
	}

	batches := chunk(issueKeys, batchSize)
	c.reporter.Status(fmt.Sprintf(
		"Loading %d Jira issues in %s of up to %d keys...",
		len(issueKeys), plural(len(batches), "batch", "batches"), batchSize,
	))

	var allIssues []issue.Issue

	for index, batch := range batches {
		c.reporter.Status(fmt.Sprintf(
			"Batch %d/%d: %s (%s loaded so far)...", index+1, len(batches),
			plural(len(batch), "key", "keys"), plural(len(allIssues), "issue", "issues"),
		))

		batchIssues, err := c.fetchBatch(ctx, batch)
		if err != nil {
			c.reporter.Failure("✗ Failed to load Jira issues")

			return nil, err
		}

		for _, raw := range batchIssues {
			allIssues = append(allIssues, toDomain(raw))
		}
	}

	c.reporter.Success(fmt.Sprintf(
		"✓ Loaded %d Jira issues in %s", len(allIssues), plural(len(batches), "batch", "batches"),
	))

	// Jira answers a search for issues the account cannot see with an empty
	// result, not an error, so wrong credentials look exactly like this.
	if len(allIssues) == 0 {
		c.reporter.Warn("⚠️  Warning: No Jira issues were retrieved for the requested keys.")
		c.reporter.Warn("   This might indicate an email + API token mismatch in your Jira credentials.")
		c.reporter.Warn(fmt.Sprintf("   Expected to find %d issues: %s", len(issueKeys), strings.Join(issueKeys, ", ")))
	}

	return allIssues, nil
}

// SearchByJQL runs a caller-supplied JQL query and returns the keys of every
// matching issue, following pagination until Jira stops handing back a token. It
// implements the application's IssueSearcher port: jira.filter.jql uses it to
// turn a query into the release issue list. An empty query returns no keys without
// calling Jira.
func (c *Client) SearchByJQL(ctx context.Context, jql string) ([]string, error) {
	if strings.TrimSpace(jql) == "" {
		return nil, nil
	}

	c.reporter.Status(fmt.Sprintf("Searching Jira issues by JQL, in pages of up to %d...", batchSize))

	// No pre-known keys: the query itself decides which issues match, so the
	// error context carries the JQL instead (see APIError). Each page after the
	// first gets a status line, so a long result shows its progress.
	rawIssues, pages, err := c.fetchPages(ctx, jql, nil, func(page, found int) {
		c.reporter.Status(fmt.Sprintf("Page %d (%s found so far)...", page, plural(found, "issue", "issues")))
	})
	if err != nil {
		c.reporter.Failure("✗ Failed to search Jira issues")

		return nil, err
	}

	keys := make([]string, 0, len(rawIssues))
	for _, raw := range rawIssues {
		keys = append(keys, raw.Key)
	}

	// A successful search that matches nothing is not an error, but it is rarely
	// what the user intended, so warn rather than report a quiet success.
	// notes.Builder adds what the empty result means for the notes.
	if len(keys) == 0 {
		c.reporter.Warn("⚠️  JQL query matched no issues.")

		return keys, nil
	}

	c.reporter.Success(fmt.Sprintf(
		"✓ Found %d Jira issue(s) matching the JQL query in %s", len(keys), plural(pages, "page", "pages"),
	))

	return keys, nil
}

// toDomain maps a Jira API issue onto the clean domain entity. A missing status
// or project becomes an empty string, and a missing or unreadable creation date
// the zero time: a ticket's display must not fail the whole run.
func toDomain(raw apiIssue) issue.Issue {
	mapped := issue.Issue{Key: raw.Key, Title: raw.Fields.Summary}

	if raw.Fields.Status != nil {
		mapped.Status = raw.Fields.Status.Name
	}

	if raw.Fields.Project != nil {
		mapped.Project = raw.Fields.Project.Key
		mapped.ProjectName = raw.Fields.Project.Name
	}

	if created, err := time.Parse(createdLayout, raw.Fields.Created); err == nil {
		mapped.Created = created
	}

	return mapped
}

// fetchBatch retrieves one batch of issues by key, building the JQL clause from
// the keys and delegating to fetchPages.
func (c *Client) fetchBatch(ctx context.Context, issueKeys []string) ([]apiIssue, error) {
	// A batch holds at most one page of keys, so its pages are not reported.
	issues, _, err := c.fetchPages(ctx, buildKeyInJQL(issueKeys), issueKeys, func(int, int) {})

	return issues, err
}

// fetchPages runs one JQL query, following nextPageToken pagination until Jira
// stops handing back a token (or returns an empty page), and returns the issues
// and how many pages it read. issueKeys is the pre-known key list (key-lookup
// path) or nil (free JQL path); it is only used to enrich an API error.
// onNextPage is called before each page after the first, with that page's
// number and the issues found so far.
func (c *Client) fetchPages(
	ctx context.Context, jql string, issueKeys []string, onNextPage func(page, found int),
) ([]apiIssue, int, error) {
	var issues []apiIssue

	pageToken := "" // Empty on the first request; Jira returns the next one.

	for pages := 1; ; pages++ {
		if pages > 1 {
			onNextPage(pages, len(issues))
		}

		page, err := c.fetchPage(ctx, jql, pageToken, issueKeys)
		if err != nil {
			return nil, 0, err
		}

		issues = append(issues, page.Issues...)

		if page.NextPageToken == "" || len(page.Issues) == 0 {
			return issues, pages, nil
		}

		pageToken = page.NextPageToken
	}
}

// plural writes a count with the singular or plural noun: "1 batch", "3 batches".
func plural(count int, singular, pluralForm string) string {
	if count == 1 {
		return fmt.Sprintf("%d %s", count, singular)
	}

	return fmt.Sprintf("%d %s", count, pluralForm)
}

// fetchPage makes a single API request and decodes one page of results.
func (c *Client) fetchPage(
	ctx context.Context, jql, pageToken string, issueKeys []string,
) (searchResponse, error) {
	requestURL := c.buildSearchURL(jql, pageToken)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, requestURL, nil)
	if err != nil {
		return searchResponse{}, &NetworkError{BaseURL: c.baseURL, Cause: err}
	}

	req.SetBasicAuth(c.email, c.apiToken)
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return searchResponse{}, &NetworkError{BaseURL: c.baseURL, Cause: err}
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return searchResponse{}, &NetworkError{BaseURL: c.baseURL, Cause: err}
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return searchResponse{}, &APIError{
			Status:          resp.StatusCode,
			StatusText:      statusText(resp),
			RequestURL:      c.baseURL + searchPath,
			IssueKeys:       issueKeys,
			JQL:             jql,
			Messages:        parseAPIMessages(body),
			ResponseDetails: string(body),
		}
	}

	var decoded searchResponse
	if err := json.Unmarshal(body, &decoded); err != nil {
		return searchResponse{}, &NetworkError{BaseURL: c.baseURL, Cause: err}
	}

	return decoded, nil
}

// buildSearchURL assembles the search endpoint URL with query parameters. A
// non-empty pageToken requests the next page of a multi-page result.
func (c *Client) buildSearchURL(jql, pageToken string) string {
	params := url.Values{}
	params.Set("jql", jql)
	params.Set("maxResults", strconv.Itoa(batchSize))
	params.Set("fields", issueFields)

	if pageToken != "" {
		params.Set("nextPageToken", pageToken)
	}

	return c.baseURL + searchPath + "?" + params.Encode()
}

// buildKeyInJQL builds a JQL clause like: key IN ("ABC-1","ABC-2"). Each key is
// escaped so a stray quote or backslash cannot break out of its string literal
// and alter the query, rather than relying on the caller having validated them.
func buildKeyInJQL(issueKeys []string) string {
	quoted := make([]string, len(issueKeys))
	for i, key := range issueKeys {
		quoted[i] = `"` + escapeJQLString(key) + `"`
	}

	return "key IN (" + strings.Join(quoted, ",") + ")"
}

// escapeJQLString escapes the two characters that are special inside a
// double-quoted JQL string literal: the backslash and the double quote. The
// backslash is escaped first so the quotes added next are not double-escaped.
func escapeJQLString(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `"`, `\"`)

	return s
}

// parseAPIMessages extracts Jira's own explanation from an error response body,
// so the user sees "Error in the JQL Query: ..." rather than raw JSON. It reads
// errorMessages, the per-field errors map, and warningMessages, in that order of
// importance. The map values are sorted so the output is deterministic. It
// returns nil when the body is not the expected JSON or carries no messages, in
// which case the caller falls back to showing the raw body.
func parseAPIMessages(body []byte) []string {
	var parsed apiErrorResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil
	}

	messages := append([]string(nil), parsed.ErrorMessages...)

	fieldErrors := make([]string, 0, len(parsed.Errors))
	for _, message := range parsed.Errors {
		fieldErrors = append(fieldErrors, message)
	}

	sort.Strings(fieldErrors)
	messages = append(messages, fieldErrors...)
	messages = append(messages, parsed.WarningMessages...)

	return messages
}

// statusText returns the HTTP reason phrase (e.g. "Not Found"), falling back to
// "Unknown" when none is available.
func statusText(resp *http.Response) string {
	const statusParts = 2 // "<code> <reason phrase>".
	if parts := strings.SplitN(resp.Status, " ", statusParts); len(parts) == statusParts && parts[1] != "" {
		return parts[1]
	}

	if text := http.StatusText(resp.StatusCode); text != "" {
		return text
	}

	return "Unknown"
}

// chunk splits items into consecutive slices of at most size elements.
func chunk[T any](items []T, size int) [][]T {
	var batches [][]T

	for start := 0; start < len(items); start += size {
		end := min(start+size, len(items))
		batches = append(batches, items[start:end])
	}

	return batches
}
