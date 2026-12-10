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

	finalPath, err := s.writer.Write(markdown, s.resolveOutputPath(in.OutputPath))
	if err != nil {
		return Result{}, err
	}

	// The notes are on disk before the caller checks the gate, so a failed gate
	// always leaves a complete notes file behind.
	return Result{CommitCount: len(commits), OutputPath: finalPath, Notes: data}, nil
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
