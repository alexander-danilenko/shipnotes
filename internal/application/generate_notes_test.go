package application_test

import (
	"context"
	"errors"
	"testing"

	"github.com/alexander-danilenko/shipnotes/internal/application"
	"github.com/alexander-danilenko/shipnotes/internal/domain/commit"
	"github.com/alexander-danilenko/shipnotes/internal/domain/issue"
	"github.com/alexander-danilenko/shipnotes/internal/domain/notes"
)

// --- fakes for the ports the service depends on ---

type fakeRepo struct {
	commits []commit.Commit
	err     error
}

func (f fakeRepo) Log(context.Context, string) ([]commit.Commit, error) {
	return f.commits, f.err
}

type fakeProvider struct{ issues []issue.Issue }

func (f fakeProvider) LoadByKeys(context.Context, []string) ([]issue.Issue, error) {
	return f.issues, nil
}

type fakeRenderer struct{ out string }

func (f fakeRenderer) Render(notes.ReleaseNotes) (string, error) { return f.out, nil }

type fakeWriter struct {
	gotContent string
	gotPath    string
}

func (f *fakeWriter) Write(content, path string) (string, error) {
	f.gotContent = content
	f.gotPath = path

	return path, nil
}

type fakeSearcher struct {
	called bool
	gotJQL string
	keys   []string
}

func (f *fakeSearcher) SearchByJQL(_ context.Context, jql string) ([]string, error) {
	f.called = true
	f.gotJQL = jql

	return f.keys, nil
}

// noopReporter discards the builder's progress messages in tests.
type noopReporter struct{}

func (noopReporter) Status(string)  {}
func (noopReporter) Success(string) {}
func (noopReporter) Failure(string) {}
func (noopReporter) Warn(string)    {}
func (noopReporter) Dim(string)     {}

func newService(repo commit.Repository, writer application.Writer, searcher application.IssueSearcher) *application.Service {
	builder := notes.NewBuilder(fakeProvider{}, nil, noopReporter{}, notes.Settings{})

	return application.New(repo, builder, fakeRenderer{out: "RENDERED"}, writer, searcher)
}

func TestRunStopsWhenTheLogFails(t *testing.T) {
	errLog := errors.New("invalid commit hash")
	searcher := &fakeSearcher{}
	writer := &fakeWriter{}

	_, err := newService(fakeRepo{err: errLog}, writer, searcher).Run(context.Background(), application.Input{
		CommitHash: "deadbee",
		OutputPath: "SHIPNOTES.md",
		JQL:        "key IN (PROJ-1)",
	})
	if !errors.Is(err, errLog) {
		t.Fatalf("got error %v, want %v", err, errLog)
	}

	if searcher.called || writer.gotPath != "" {
		t.Errorf("run went on after the error: searched %v, wrote to %q", searcher.called, writer.gotPath)
	}
}

func TestRunSearchesWhenJQLProvided(t *testing.T) {
	repo := fakeRepo{commits: []commit.Commit{
		{CanonicalHash: "h1", Hash: "h1", Topic: "PROJ-1: thing", Authors: []string{"Jane"}},
	}}

	// A non-empty JQL -> the searcher port resolves the release issue list.
	searcher := &fakeSearcher{keys: []string{"PROJ-1"}}
	writer := &fakeWriter{}

	result, err := newService(repo, writer, searcher).Run(context.Background(), application.Input{
		CommitHash: "HEAD~1",
		OutputPath: "SHIPNOTES.md",
		JQL:        "key IN (PROJ-1)",
	})
	if err != nil {
		t.Fatalf("run: %v", err)
	}

	if !searcher.called {
		t.Error("expected the searcher port to be called when a JQL query is given")
	}

	if searcher.gotJQL != "key IN (PROJ-1)" {
		t.Errorf("jql: got %q, want %q", searcher.gotJQL, "key IN (PROJ-1)")
	}

	if result.CommitCount != 1 {
		t.Errorf("commit count: got %d, want 1", result.CommitCount)
	}

	if writer.gotContent != "RENDERED" {
		t.Errorf("writer content: got %q, want RENDERED", writer.gotContent)
	}
	// The path reaches the writer as the cli resolved it.
	if writer.gotPath != "SHIPNOTES.md" {
		t.Errorf("writer path: got %q, want SHIPNOTES.md", writer.gotPath)
	}
}

func TestRunSkipsSearchWhenJQLEmpty(t *testing.T) {
	repo := fakeRepo{commits: []commit.Commit{
		{CanonicalHash: "h1", Hash: "h1", Topic: "PROJ-1: thing", Authors: []string{"Jane"}},
	}}
	searcher := &fakeSearcher{}

	_, err := newService(repo, &fakeWriter{}, searcher).Run(context.Background(), application.Input{
		CommitHash: "HEAD~1",
	})
	if err != nil {
		t.Fatalf("run: %v", err)
	}

	if searcher.called {
		t.Error("searcher must not be called when no JQL query is given")
	}
}

func TestRunSkipsSearchWithoutSearcher(t *testing.T) {
	// Jira off: no searcher is wired, so a configured JQL query is ignored.
	repo := fakeRepo{commits: []commit.Commit{
		{CanonicalHash: "h1", Hash: "h1", Topic: "PROJ-1: thing", Authors: []string{"Jane"}},
	}}
	writer := &fakeWriter{}

	result, err := newService(repo, writer, nil).Run(context.Background(), application.Input{
		CommitHash: "HEAD~1",
		JQL:        "key IN (PROJ-1)",
	})
	if err != nil {
		t.Fatalf("run: %v", err)
	}

	if result.CommitCount != 1 || writer.gotContent != "RENDERED" {
		t.Errorf("result = %+v, content = %q; want 1 commit and RENDERED", result, writer.gotContent)
	}
}
