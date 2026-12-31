// Package application holds the two use cases. Service runs "generate release
// notes": it validates the range, reads the commits, optionally searches Jira
// for the filter tickets, builds the model, renders it and writes it.
// RenderService runs "render saved notes" (`shipnotes render`): it reads a
// document that --format=json wrote, renders it and writes it, with no git or
// Jira.
//
// Both work only through ports and know no concrete adapter. The cli wires the
// adapters in; the domain stays unaware that an application layer exists.
package application

import (
	"context"
	"fmt"

	"github.com/alexander-danilenko/shipnotes/internal/domain/commit"
	"github.com/alexander-danilenko/shipnotes/internal/domain/notes"
)

// Service runs the shipnotes use case. Build one with New.
type Service struct {
	repo     commit.Repository
	builder  *notes.Builder
	renderer notes.Renderer
	writer   Writer
	searcher IssueSearcher
}

// New constructs the Service from its ports and configuration. searcher is nil
// when Jira is off; Run then ignores Input.JQL and makes no search.
func New(
	repo commit.Repository,
	builder *notes.Builder,
	renderer notes.Renderer,
	writer Writer,
	searcher IssueSearcher,
) *Service {
	return &Service{
		repo:     repo,
		builder:  builder,
		renderer: renderer,
		writer:   writer,
		searcher: searcher,
	}
}

// Run executes the full flow: validate the commit, read the commits, resolve the
// filter's ticket keys from the JQL query (when given), build the model, render
// it, and write it to disk. The result carries the model, gate failures
// included, for the caller to report.
func (s *Service) Run(ctx context.Context, in Input) (Result, error) {
	valid, err := s.repo.Validate(ctx, in.CommitHash)
	if err != nil {
		return Result{}, err
	}

	if !valid {
		return Result{}, fmt.Errorf(
			"invalid commit hash: %s. The commit does not exist in the current repository. "+
				"Make sure you're running this command from a git repository", in.CommitHash,
		)
	}

	commits, err := s.repo.Log(ctx, in.CommitHash)
	if err != nil {
		return Result{}, err
	}

	// Nil keys mean "no filter"; the builder tells that apart from a query that
	// matched nothing.
	var filterKeys []string
	if in.JQL != "" && s.searcher != nil {
		filterKeys, err = s.searcher.SearchByJQL(ctx, in.JQL)
		if err != nil {
			return Result{}, err
		}
	}

	data, err := s.builder.Build(ctx, commits, filterKeys)
	if err != nil {
		return Result{}, err
	}

	markdown, err := s.renderer.Render(data)
	if err != nil {
		return Result{}, err
	}

	finalPath, err := s.writer.Write(markdown, in.OutputPath)
	if err != nil {
		return Result{}, err
	}

	// The notes are on disk before the caller checks the gate, so a failed gate
	// always leaves a complete notes file behind.
	return Result{CommitCount: len(commits), OutputPath: finalPath, Notes: data}, nil
}

// Input is everything the use case needs from the caller.
type Input struct {
	CommitHash string
	// OutputPath is where to write, passed to the Writer as is: the cli has
	// already resolved it (a relative path placed inside the repository
	// directory, or "-" for standard output). It must not be empty.
	OutputPath string
	// JQL is the optional jira.filter.jql query that selects the release's
	// tickets, passed as configured. When empty, or when the Service has no
	// searcher (Jira off), no filter applies and every ticket in the commit
	// range is kept.
	JQL string
}

// Result reports what happened, so the caller can print a friendly summary
// and pick the exit code.
type Result struct {
	CommitCount int
	OutputPath  string
	// Notes is the model that was written. Its GateFailures, when any, mean
	// the release gate failed; the commits and tickets they name are in it.
	Notes notes.ReleaseNotes
}
