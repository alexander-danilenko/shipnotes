---
description: Link commits, pull requests, and Jira tickets in the release notes.
---

# Add links

In this article, you add links to commits, pull requests, and tickets.

:::info[Terms in this article]

- **Subject**: the first line of a commit message.
- **Ticket key**: the name of a Jira ticket, such as `PROJ-123`.
- **Preprocessor**: a step that changes references in the commit text into links.

:::

There are two types of links:

| Link | Example | How to get it |
|---|---|---|
| The hash at the start of a commit line | `36a4a95` | `shipnotes` adds it if it knows your GitHub repository. |
| A reference in the text of a commit | `(#123)` or `PROJ-123` | You turn on a preprocessor. |

## Link the commit hashes

`shipnotes` finds your GitHub repository from your git remotes. Usually, you do not need to configure it. It tries these remotes in this order:

1. `origin`
2. `upstream`

It uses the first one with the URL of a repository on a server. For example, if `origin` is a local folder, the links go to the repository of `upstream`. `shipnotes` does not try other remotes, and `git.remote` does not change this order.

If `shipnotes` finds no repository, it prints a warning and writes the release notes without links. To correct this, set `github.repo`:

```yaml title=".shipnotes.yml"
# yaml-language-server: $schema=https://raw.githubusercontent.com/alexander-danilenko/shipnotes/master/schema/shipnotes.schema.json

github:
  repo: acme/widgets
```

## Link references in the text

There are two preprocessors, one for GitHub and one for Jira. You can use one or both. List them in `preprocessors`.

### GitHub references

This config turns on the preprocessor for GitHub:

```yaml title=".shipnotes.yml"
# yaml-language-server: $schema=https://raw.githubusercontent.com/alexander-danilenko/shipnotes/master/schema/shipnotes.schema.json

preprocessors:
  - github_markdown_links
```

The preprocessor changes these texts:

| Text in the commit | Text in the release notes |
|---|---|
| `(#123)` | `[(#123)](https://github.com/acme/widgets/pull/123)` |
| `36a4a95` | `[36a4a95](https://github.com/acme/widgets/commit/<full hash>)` |

- It links only pull requests and commits that exist on GitHub. An issue number stays plain text.
- It needs no GitHub token.
- It needs a repository on `github.com`. If there is none, `shipnotes` stops with an error.

### Jira references

The preprocessor for Jira is `jira_markdown_links`. To use it, add it to the list `preprocessors`. It changes this text:

| Text in the commit | Text in the release notes |
|---|---|
| `PROJ-1` | `[PROJ-1](https://acme.atlassian.net/browse/PROJ-1)` |

- It links only the ticket keys that `shipnotes` found in that commit. A word such as `UTF-8` stays plain text.
- It needs Jira. If Jira is off, `shipnotes` stops with an error. Read [Show Jira tickets](jira.md).

:::note

`shipnotes` adds the links after it groups the commits. Your routing rules always test the original text.

:::

## Next step

[Write a Markdown template](templates.md)
