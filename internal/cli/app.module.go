package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"time"

	"github.com/alexander-danilenko/shipnotes/internal/application"
	"github.com/alexander-danilenko/shipnotes/internal/domain/issue"
	"github.com/alexander-danilenko/shipnotes/internal/domain/notes"
	"github.com/alexander-danilenko/shipnotes/internal/infrastructure/config"
	"github.com/alexander-danilenko/shipnotes/internal/infrastructure/fileoutput"
	"github.com/alexander-danilenko/shipnotes/internal/infrastructure/git"
	"github.com/alexander-danilenko/shipnotes/internal/infrastructure/jira"
	"github.com/alexander-danilenko/shipnotes/internal/infrastructure/jsonoutput"
	"github.com/alexander-danilenko/shipnotes/internal/infrastructure/markdown"
	"github.com/alexander-danilenko/shipnotes/internal/infrastructure/stdoutput"
	"github.com/alexander-danilenko/shipnotes/internal/infrastructure/terminal"
)

// This file is the composition root, the Go counterpart of a NestJS AppModule
// or an ASP.NET Program.cs: the one place that knows which concrete adapter
// backs each port. newAppModule builds the use case, and each provide function
// builds one dependency. Every service takes its dependencies through its
// constructor (application.New, notes.NewBuilder), so no DI container is needed.

// newAppModule wires the concrete infrastructure adapters into the application
// service, and resolves the range start.
func newAppModule(
	ctx context.Context, console *terminal.Console, stdout io.Writer, cfg config.Config, opts options,
	repoDir, version string,
) (*application.Service, string, error) {
	settings, err := builderSettings(cfg)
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

	settings.Coordinates = notes.Coordinates{GithubBaseURL: repository.githubBaseURL}
	if cfg.Jira.Enabled {
		settings.Coordinates.JiraBaseURL = cfg.Jira.BaseURL
	}

	settings.GeneratedAt = time.Now()

	settings.Run = repository.run
	if cfg.Jira.Enabled {
		settings.Run.JiraFilterJQL = cfg.Jira.Filter.JQL
	}

	renderer, err := provideRenderer(cfg, opts.format, version)
	if err != nil {
		return nil, "", err
	}

	provider, searcher, ticketFields := provideIssueClient(cfg, console)
	settings.TicketFields = ticketFields
	githubIndex := provideGithubIndex(ctx, githubLinks, repoDir, repository.githubBaseURL)

	service := application.New(
		git.New(repoDir, console, repository.shippedRef),
		notes.NewBuilder(provider, githubIndex, console, settings),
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

// provideIssueClient returns the Jira client as both the issue provider and
// the issue searcher, or two untyped nils when Jira is off, so a Jira-off run
// never makes a network request (KTD7). The nils must stay untyped: a nil
// *jira.Client stored in an interface would not compare equal to nil. It also
// returns the aliases of the jira.fields entries every ticket carries; the
// client leaves out an alias a template cannot use.
//
//nolint:ireturn // reason: the caller needs the two ports, and an untyped nil for each when Jira is off.
func provideIssueClient(
	cfg config.Config, console *terminal.Console,
) (issue.Provider, application.IssueSearcher, []string) {
	if !cfg.Jira.Enabled {
		return nil, nil, nil
	}

	fields := make([]jira.ConfiguredField, 0, len(cfg.Jira.Fields))
	for _, field := range cfg.Jira.Fields {
		fields = append(fields, jira.ConfiguredField{Alias: field.Alias, Field: field.Field, Source: field.Source})
	}

	client := jira.New(cfg.Jira.BaseURL, cfg.Jira.Email, cfg.Jira.Token, fields, console)

	return client, client, client.FieldAliases()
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
func provideGithubIndex(ctx context.Context, githubLinks bool, repoDir, baseURL string) notes.GithubIndex {
	if !githubLinks {
		return nil
	}

	return git.NewGithubIndex(repoDir, git.MatchingRemote(ctx, repoDir, baseURL), baseURL)
}
