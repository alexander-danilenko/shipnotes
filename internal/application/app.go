// Package application holds the use-case orchestration: it runs the end-to-end
// "generate release notes" flow by coordinating the domain ports (read commits,
// load issues, render, report progress) without knowing how any of them are
// implemented. The interface (cli) layer wires concrete adapters into it; the
// domain stays unaware that an application layer exists.
package application

import (
	"context"
	"fmt"
	"path/filepath"

	"github.com/alexander-danilenko/shipnotes/internal/domain/commit"
	"github.com/alexander-danilenko/shipnotes/internal/domain/notes"
)

// Writer persists the rendered notes and reports the final path. The fileoutput
// adapter implements it. It is an application port because writing the document
// is orchestration plumbing, not domain logic.
type Writer interface {
	Write(content, path string) (string, error)
}

// IssueSearcher resolves a JQL query into the keys of the issues it matches,
// used only when the config sets jira.filter.jql. The Jira client implements it. Keeping
// it behind a port lets the use case turn the query into the release issue list
// without the application layer depending on the Jira adapter.
type IssueSearcher interface {
	SearchByJQL(ctx context.Context, jql string) ([]string, error)
}

// Service runs the shipnotes use case. Build one with New.
type Service struct {
	repo     commit.Repository
	builder  *notes.Builder
	renderer notes.Renderer
	writer   Writer
	searcher IssueSearcher
	repoDir  string
}

// New constructs the Service from its ports and configuration. searcher is nil
// when Jira is off; Run then ignores Input.JQL and makes no search. repoDir is
// the repository directory: a relative output path is written inside it.
func New(
	repo commit.Repository,
	builder *notes.Builder,
	renderer notes.Renderer,
	writer Writer,
	searcher IssueSearcher,
	repoDir string,
) *Service {
	return &Service{
		repo:     repo,
		builder:  builder,
		renderer: renderer,
		writer:   writer,
		searcher: searcher,
		repoDir:  repoDir,
	}
}

// Input is everything the use case needs from the caller.
type Input struct {
	CommitHash string
	// OutputPath is the file to write; a relative path is placed inside the
	// repository directory. It must not be empty: the caller names the file.
	OutputPath string
	// JQL is the optional jira.filter.jql query that selects the release's
	// tickets, passed as configured. When empty, or when the Service has no
	// searcher (Jira off), no filter applies and every ticket in the commit
	// range is kept.
	JQL string
}

// Result reports what happened, so the caller can print a friendly summary.
type Result struct {
	CommitCount int
	OutputPath  string
}

// Run executes the full flow: validate the commit, read the commits, resolve the
// filter's ticket keys from the JQL query (when given), build the model, render
// it, and write it to disk.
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

	finalPath, err := s.writer.Write(markdown, s.resolveOutputPath(in.OutputPath))
	if err != nil {
		return Result{}, err
	}

	return Result{CommitCount: len(commits), OutputPath: finalPath}, nil
}

// resolveOutputPath turns the requested output path into the path we will
// actually write to: absolute paths are used as-is, relative paths are placed
// inside the repository directory. It never picks a file name.
func (s *Service) resolveOutputPath(outputPath string) string {
	if filepath.IsAbs(outputPath) {
		return outputPath
	}

	return filepath.Join(s.repoDir, outputPath)
}
