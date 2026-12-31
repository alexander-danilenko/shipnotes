---
description: Connect shipnotes to Jira, and group commits by the status of their tickets.
---

# Show Jira tickets

In this article, you connect `shipnotes` to Jira. Then you group commits by the status of their tickets.

:::info[Terms in this article]

- **Ticket**: a Jira issue.
- **Ticket key**: the name of a ticket, such as `PROJ-123`.
- **Group**: a section of the release notes.
- **Routing rule**: a rule in the config that puts commits in groups.
- **Missing ticket**: a ticket that you planned for the release, but that no commit names.
- **Release gate**: the check that tells your CI pipeline if the release breaks one of your rules.

:::

## Prerequisites

- Your commit messages contain ticket keys. For example: `PROJ-1 Add login form`.
- You have the email of a Jira account and an [API token](https://id.atlassian.com/manage-profile/security/api-tokens) for it.

## Step 1: Save your account in a private file

1. Create the file `.env` in the root folder of your repository.
2. Write the email and the token in the file:

   ```bash title=".env"
   JIRA_EMAIL=me@acme.com
   JIRA_API_TOKEN=your-token
   ```

3. Add `.env` to `.gitignore`.

:::caution

Do not commit the token. A person who has the token can read your Jira site. If `shipnotes` finds a token in `.shipnotes.yml`, it prints a warning.

:::

## Step 2: Turn on Jira in the config

Add the section `jira` to your config:

```yaml title=".shipnotes.yml"
# yaml-language-server: $schema=https://raw.githubusercontent.com/alexander-danilenko/shipnotes/master/schema/shipnotes.schema.json

jira:
  enabled: true
  base_url: https://acme.atlassian.net
  email: ${JIRA_EMAIL}
  token: ${JIRA_API_TOKEN}
```

Replace the address in `base_url` with the address of your Jira site. `shipnotes` reads the email and the token from the file `.env`.

## Step 3: Tell `shipnotes` where the ticket keys are

By default, `shipnotes` finds a ticket key only at the start of the subject, the first line of a commit message. If your keys are in a different place, set a pattern:

| Your commit messages | Config |
|---|---|
| `PROJ-1 Add login form` | No change is necessary. |
| `feat(PROJ-1): add login form` | `commit_subject_regex: /\b([A-Z][A-Z0-9]+-[0-9]+)\b/` |
| The key is in the lines after the subject | `commit_body_regex: /\b[A-Z]+-[0-9]+\b/` |

Both keys are in the section `jira`. If a pattern contains a group in parentheses, that group is the ticket key.

## Example: group commits by ticket status

These are the commits in the range, and the tickets in Jira:

| Commit | Ticket status in Jira |
|---|---|
| `PROJ-1 Add login form` | Done |
| `PROJ-2 Stop crash on empty cart` | In Progress |
| `PROJ-3 Add dark theme` | In Progress |
| `Update the logo` | No ticket |

This config has one group for finished tickets and one group for all other tickets:

```yaml title=".shipnotes.yml"
# yaml-language-server: $schema=https://raw.githubusercontent.com/alexander-danilenko/shipnotes/master/schema/shipnotes.schema.json

jira:
  enabled: true
  base_url: https://acme.atlassian.net
  email: ${JIRA_EMAIL}
  token: ${JIRA_API_TOKEN}

groups:
  - name: Done
  - name: Not done

routing:
  - ticket_status_label: /^done$/i
    actions:
      - add_group: Done
      - break

  - ticket_status_label: /./
    actions:
      - add_group: Not done
```

`shipnotes` writes this file:

```markdown title="SHIPNOTES.md"
## Changelog

### Done

- `b0e7ee9` PROJ-1 Add login form by `Jane Smith`

### Not done

- `438008c` PROJ-2 Stop crash on empty cart by `Jane Smith`
- `d34e998` PROJ-3 Add dark theme by `Jane Smith`

### Ungrouped

- `7f8d5c8` Update the logo by `Jane Smith`
```

The last commit has no ticket, so no ticket condition matches it.

## Ticket conditions

You can use these conditions in a routing rule if Jira is on:

| Condition | It tests |
|---|---|
| `ticket_status_label` | The status of the ticket, such as "Done". |
| `ticket_title` | The title of the ticket. |
| `ticket_project_code` | The key of the project, such as `PROJ`. |
| `ticket_project_name` | The name of the project. |
| `ticket_filter_match` | If the ticket is planned for the release. Read [Compare commits with your release plan](release-list.md). |

A commit can have more than one ticket. A condition is true if **one or more** of its tickets match. A ticket condition is never true for a commit without tickets.

## Load more fields from Jira

`shipnotes` loads the title, the status, the project, and the creation date of each ticket. To load more, list the fields in `jira.fields`:

```yaml title=".shipnotes.yml"
# yaml-language-server: $schema=https://raw.githubusercontent.com/alexander-danilenko/shipnotes/master/schema/shipnotes.schema.json

jira:
  fields:
    - flagged: customfield_10002
    - fix_versions: fixVersions
```

The left side is a name that you select. The right side is the ID or the name of the field in Jira. A Markdown template can then show the value as `ticket.fields.flagged`.

If `shipnotes` cannot load a field, it prints a warning and uses an empty text.

## Set the names of projects

`shipnotes` uses the project names from Jira. To use different names, or to set the order of the projects, list them in `jira.projects`:

```yaml title=".shipnotes.yml"
# yaml-language-server: $schema=https://raw.githubusercontent.com/alexander-danilenko/shipnotes/master/schema/shipnotes.schema.json

jira:
  projects:
    - FE: Frontend
    - INFRA: Infrastructure
```

## Use Jira with `--workdir`

With [`--workdir`](range.md#select-commits-by-folder), `shipnotes` keeps only the commits of the folders that you select. It then looks for tickets only in these commits.

Limit `jira.filter.jql` to the same project. If the query also returns tickets of other projects, `shipnotes` lists those tickets as missing.

:::caution

If your config contains `fail_on: [missing_tickets]`, each of those tickets makes the [release gate](ci-gate.md) fail.

:::

## Next step

[Compare commits with your release plan](release-list.md)
