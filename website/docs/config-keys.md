---
description: All config keys of shipnotes, with their default values.
---

# Config reference

This article lists all keys that `.shipnotes.yml` can contain. All keys are optional, but some keys are necessary if Jira is on.

## Grouping

| Key | Default | What it does | Read |
|---|---|---|---|
| `groups` | None | Lists the sections of the release notes. Each item has a `name` and an optional `description`. The description is only for readers of the config. | [Group commits](routing.md) |
| `routing` | None | Lists the routing rules. | [Group commits](routing.md) |
| `fail_on` | `[]` | Lists the fail checks: `ungrouped`, `missing_tickets`. | [Stop a bad release in CI](ci-gate.md) |

## Git and GitHub

| Key | Default | What it does | Read |
|---|---|---|---|
| `git.last_ref` | The newest release tag | Sets the range start. | [Choose the range](range.md) |
| `git.remote` | The first remote | Names the remote with the release tags. | [Choose the range](range.md) |
| `git.shipped_ref` | The default branch of the repository | Names the branch or tag with your released work. | [Find work that already shipped](already-shipped.md) |
| `github.repo` | The repository of the remote `origin`, then `upstream` | Names the GitHub repository for links. | [Add links](links.md) |

## Jira

| Key | Default | What it does |
|---|---|---|
| `jira.enabled` | `false` | Turns on Jira. |
| `jira.base_url` | None | The address of your Jira site. Necessary if Jira is on. |
| `jira.email` | None | The email of the Jira account. Necessary if Jira is on. |
| `jira.token` | None | The API token of the account. Necessary if Jira is on. |
| `jira.commit_subject_regex` | `/^[a-z]+-[0-9]+/i` | The pattern that finds ticket keys in the subject. |
| `jira.commit_body_regex` | None | The pattern that finds ticket keys in the full commit message. |
| `jira.projects` | The names from Jira | Sets the names and the order of the projects. |
| `jira.fields` | None | Lists more fields to load for each ticket. |
| `jira.filter.jql` | None | The query that selects the [release list](release-list.md). |

For all Jira keys, read [Show Jira tickets](jira.md).

## Output

| Key | Default | What it does | Read |
|---|---|---|---|
| `preprocessors` | None | Lists the steps that add links: `github_markdown_links`, `jira_markdown_links`. | [Add links](links.md) |
| `markdown.template` | The built-in template | Sets the layout of the Markdown file. | [Write a Markdown template](templates.md) |

## Environment

| Key | Default | What it does | Read |
|---|---|---|---|
| `env_files` | `[.env]` | Lists the files with environment variables. | [Configure `shipnotes`](configuration.md#load-variables-from-a-file) |

## Read the default config

The file [`default.config_template.yml`](https://github.com/alexander-danilenko/shipnotes/blob/master/templates/default.config_template.yml) contains the default values and a comment for each key.

## Next step

[JSON output](json-output.md)
