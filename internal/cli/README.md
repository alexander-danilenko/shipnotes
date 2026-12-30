# `cli` — the command line

The interface layer and the composition root. `cli.controller.go` turns the command line into a run: parse arguments, load and validate the config, build the app module, run the use case and print the result as an exit code. `shipnotes render` takes a shorter path: load the config only for its template, then render a saved JSON document. `app.module.go` is the one place that builds every infrastructure adapter and wires it into the application services. This is the only package that imports every other layer.

## File map

Files are named `<subject>.<role>.go` and grouped by role (see "File naming" in the root `CLAUDE.md`).

```text
Module
  app.module.go              Composition root: newAppModule, newRenderModule and one provide function per dependency.
Controller
  cli.controller.go          Run, the program entry: args -> config -> module -> use case -> exit code; runRender for render.
Services
  resolver.service.go        Settles the GitHub base URL, shipped ref and range start, and records how each was chosen.
Mappers
  settings.mapper.go         config.Config -> notes.Settings (groups, rules, ticket regexes).
DTOs
  notice.dto.go              One message the resolver wants shown to the user.
Enums
  notice_severity.enum.go    Whether a notice prints as a note or a warning.
Helpers
  args.go                    Pre-scans --<config.key>= overrides, parses the fixed flags and the init/render commands, usage text.
  init.go                    `shipnotes init <template>`: writes an embedded config template (never the default).
  print_config_error.go      Prints config-validation problems, each with its key and source.
  repo.go                    Finds the repository directory (--repo-dir, else the git root).
  repository_context.go      What the resolver settled on, the run record for the notes, plus its notices.
Tests
  app.module_test.go         Disabled Jira and GitHub links give untyped nils.
  args_test.go               Argument parsing and the -- terminator.
  cli.controller_test.go     End-to-end runs against real git repositories, with and without a config file.
  cli_render.controller_test.go  End-to-end render: stdout, stdin, repo-relative paths, no config, --template, the Jira gate, versions, errors.
  init_test.go               Every config template is valid and works.
  repo_test.go               Repository directory resolution.
  resolver.service_test.go   Resolver decisions and the run record, with fake git lookups.
  template_markdown_test.go  Each config template's Markdown matches its golden file.
  website_examples_test.go   The website's template examples are the shipped templates and show their real output.
```
