package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"slices"

	"github.com/alexander-danilenko/shipnotes/internal/application"
	"github.com/alexander-danilenko/shipnotes/internal/domain/notes"
	"github.com/alexander-danilenko/shipnotes/internal/domain/routing"
	"github.com/alexander-danilenko/shipnotes/internal/infrastructure/config"
	"github.com/alexander-danilenko/shipnotes/internal/infrastructure/fileoutput"
	"github.com/alexander-danilenko/shipnotes/internal/infrastructure/git"
	"github.com/alexander-danilenko/shipnotes/internal/infrastructure/jira"
	"github.com/alexander-danilenko/shipnotes/internal/infrastructure/jsonoutput"
	"github.com/alexander-danilenko/shipnotes/internal/infrastructure/markdown"
	"github.com/alexander-danilenko/shipnotes/internal/infrastructure/stdoutput"
	"github.com/alexander-danilenko/shipnotes/internal/infrastructure/terminal"
)

// This file is the composition root: the one place that knows which concrete
// adapter backs each port. newAppModule builds the use case, and each provide
// function builds one dependency. Every service takes its dependencies through
// its constructor (application.New, notes.NewBuilder), so no DI container is
// needed.

// newAppModule wires the concrete infrastructure adapters into the application
// service, and resolves the range start. It first checks that git can read the
// repository, so the run stops with git's reason before any lookup.
func newAppModule(
	ctx context.Context, console *terminal.Console, stdout io.Writer, cfg config.Config, opts options,
	repoDir, version string,
) (*application.Service, string, error) {
	if err := git.CheckRepository(ctx, repoDir); err != nil {
		return nil, "", err
	}

	jiraSettings, searcher, err := provideJira(cfg, console)
	if err != nil {
		return nil, "", err
	}

	githubLinks := slices.Contains(cfg.Preprocessors, config.PreprocessorGithubLinks)

	repository, err := newResolver(repoDir).resolve(ctx, cfg.Github, cfg.Git, opts.ref, githubLinks)

	// Print before checking the error, so a warning that came before a fatal
	// error is still shown.
	printNotices(console, repository.notices)

	if err != nil {
		return nil, "", err
	}

	renderer, err := provideRenderer(cfg, opts.format, version)
	if err != nil {
		return nil, "", err
	}

	repository.run.Workdirs = workdirPaths(repoDir, opts.workdirs)

	githubIndex := provideGithubIndex(githubLinks, repoDir, repository)

	service := application.New(
		git.New(repoDir, console, repository.shippedRef, repository.run.Workdirs...),
		notes.NewBuilder(githubIndex, console, builderSettings(cfg, repository, jiraSettings)),
		renderer,
		provideWriter(opts.output, stdout),
		searcher,
	)

	return service, repository.rangeStart, nil
}

// newRenderModule wires the render use case: the JSON reader (standard input
// for "-"), the Markdown renderer on templateText (--template, else the
// config's markdown.template), and the writer -o picks. It needs no git, Jira or resolver.
func newRenderModule(
	stdout io.Writer, templateText string, opts options, version string,
) (*application.RenderService, error) {
	renderer, err := markdown.New(templateText, jsonoutput.New(outputSchemaURL(version)))
	if err != nil {
		// A --template file was not checked by the config gates, so name it.
		if templateErr, ok := errors.AsType[*markdown.TemplateError](err); ok && opts.templateFile != "" {
			return nil, fmt.Errorf("--template %s: %w", opts.templateFile, templateErr)
		}

		return nil, err
	}

	return application.NewRenderService(
		jsonoutput.NewReader(os.Stdin, majorVersion(version)),
		renderer,
		provideWriter(opts.output, stdout),
	), nil
}

// provideWriter returns the writer -o picks: standard output for "-", else the
// output file.
//
//nolint:ireturn // reason: the caller needs the application.Writer port, not one of its two adapters.
func provideWriter(output string, stdout io.Writer) application.Writer {
	if output == stdoutTarget {
		return stdoutput.New(stdout)
	}

	return fileoutput.New()
}

// provideJira returns the builder's Jira settings and the issue searcher, both
// backed by one Jira client. With Jira off both are nil, so the run never makes
// a network request (KTD7). The nil searcher must stay untyped: a nil
// *jira.Client stored in the interface would not compare equal to nil.
//
// The config has already passed gate 3, so its Jira regexes compile; an error
// here would mean validation missed one, and is returned rather than panicking.
//
//nolint:ireturn // reason: the caller needs the searcher port, and an untyped nil when Jira is off.
func provideJira(cfg config.Config, console *terminal.Console) (*notes.Jira, application.IssueSearcher, error) {
	if !cfg.Jira.Enabled {
		return nil, nil, nil
	}

	ticketSubject, err := routing.ParseRegex(cfg.Jira.CommitSubjectRegex)
	if err != nil {
		return nil, nil, err
	}

	var ticketBody *regexp.Regexp
	if cfg.Jira.CommitBodyRegex != "" {
		if ticketBody, err = routing.ParseRegex(cfg.Jira.CommitBodyRegex); err != nil {
			return nil, nil, err
		}
	}

	projects := make([]notes.ProjectName, 0, len(cfg.Jira.Projects))
	for _, project := range cfg.Jira.Projects {
		projects = append(projects, notes.ProjectName{Key: project.Key, Title: project.Name})
	}

	fields := make([]jira.ConfiguredField, 0, len(cfg.Jira.Fields))
	for _, field := range cfg.Jira.Fields {
		fields = append(fields, jira.ConfiguredField{Alias: field.Alias, Field: field.Field, Source: field.Source})
	}

	client := jira.New(cfg.Jira.BaseURL, cfg.Jira.Email, cfg.Jira.Token, fields, console)

	return &notes.Jira{
		Issues:        client,
		BaseURL:       cfg.Jira.BaseURL,
		FilterJQL:     cfg.Jira.Filter.JQL,
		TicketSubject: ticketSubject,
		TicketBody:    ticketBody,
		Projects:      projects,
		// The client leaves out an alias that a template cannot use.
		TicketFields:       client.FieldAliases(),
		ReplaceTicketLinks: slices.Contains(cfg.Preprocessors, config.PreprocessorJiraLinks),
	}, client, nil
}

// provideRenderer returns the renderer --format picks: the JSON renderer, or the
// Markdown renderer that runs markdown.template on the JSON output.
//
//nolint:ireturn // reason: the caller needs the notes.Renderer port, not one of its two adapters.
func provideRenderer(cfg config.Config, format, version string) (notes.Renderer, error) {
	jsonRenderer := jsonoutput.New(outputSchemaURL(version))
	if format != formatMarkdown {
		return jsonRenderer, nil
	}

	// The config passed gate 3, so its template parses; an error here means
	// validation missed a problem.
	markdownRenderer, err := markdown.New(cfg.Markdown.Template, jsonRenderer)
	if err != nil {
		return nil, err
	}

	return markdownRenderer, nil
}

// provideGithubIndex returns the GitHub index the builder asks which pull requests
// and commits exist, or untyped nil when the github_markdown_links
// preprocessor is off, so a run without it asks the remote nothing more.
//
//nolint:ireturn // reason: an untyped nil is needed; a nil *git.GithubIndex in the interface would not equal nil.
func provideGithubIndex(githubLinks bool, repoDir string, repository repositoryContext) notes.GithubIndex {
	if !githubLinks {
		return nil
	}

	return git.NewGithubIndex(repoDir, repository.githubRemote, repository.githubBaseURL)
}
