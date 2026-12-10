# `config` — the configuration

Loads and validates the shipnotes configuration. It layers `.shipnotes.yml` and `.shipnotes.local.yml` over the embedded default config, `templates/default.config_template.yml`, which holds every default (gates 1 and 2), loads the env files, applies env-var and flag overrides, and validates the result (gate 3), reporting every problem with its key and source. The `*.dto.go` structs are the config file format: their YAML tags are the keys a user writes, kept in step with `schema/shipnotes.schema.json`.

## File map

Files are named `<subject>.<role>.go` and grouped by role (see "File naming" in the root `CLAUDE.md`).

```text
Services
  checker.service.go       The gate checker: the rules every gate applies.
DTOs
  config.dto.go            Config: the whole configuration.
  action.dto.go            One routing action, as written in YAML.
  document.dto.go          One parsed config layer: a file, or the embedded default.
  files.dto.go             The config layers below the overrides: the default and the files.
  filter.dto.go            jira.filter: the JQL that names the release's tickets.
  git.dto.go               git: range start, remote and shipped ref.
  github.dto.go            github: the repository used for links.
  group.dto.go             One output group.
  jira.dto.go              jira: connection and how commits are tied to tickets.
  jira_field.dto.go        One jira.fields entry: an alias and a Jira field ID or name.
  markdown.dto.go          markdown: the Markdown template.
  override.dto.go          One env-var or flag override.
  problem.dto.go           One thing wrong with the config, with its source (+ DefaultSource).
  project.dto.go           One configured Jira project.
  rule.dto.go              One routing rule, as written in YAML.
Enums
  action_kind.enum.go      add_group, skip, break, tag or fail.
  fail_check.enum.go       The fail_on checks: missing_tickets and ungrouped.
  gate.enum.go             The three validation gates.
  op.enum.go               How an override changes a value: =, += or ^=.
  preprocessor.enum.go     The preprocessors that rewrite commit text.
Errors
  validation.errors.go     ValidationError: every problem found at one gate.
Helpers
  dotenv.go                Reads one env file into the process environment.
  env_files.go             LoadEnvFiles: loads every file in env_files.
  envref.go                Replaces $NAME / ${NAME} values with the variable.
  file.go                  LoadFiles: merges the default and the config files (gates 1-2).
  finalize.go              Finalize: applies overrides and runs gate 3.
  merge.go                 Layers default, then main, then local; a null section keeps the map below.
  override.go              EnvOverrides and FlagOverride, and how they apply.
  paths.go                 Every overridable key path and its env-var name.
  rule_walk.go             The one routing rule walk: checks and builds each rule.
  secret.go                Warns about a plain jira.token in the committed file.
  shape_error.go           Reports a YAML value of the wrong shape.
  sources.go               Which file or override set each key.
Package doc
  doc.go                   Package documentation: the load and validation flow.
Tests
  checker.service_test.go  The three gates and their problems.
  dotenv_test.go           Env file parsing.
  env_files_test.go        Env file loading order and precedence.
  envref_test.go           $NAME expansion.
  file_test.go             Finding, decoding and checking config files over the default.
  merge_test.go            Local-over-main merging.
  override_test.go         Env and flag overrides.
  paths_test.go            Key paths and env-var names.
  schema_sync_test.go      Config keys and defaults match schema/shipnotes.schema.json.
  secret_test.go           The committed-token warning.
```
