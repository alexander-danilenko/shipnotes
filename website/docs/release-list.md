---
description: Use a Jira query to find planned tickets without commits, and commits without a planned ticket.
---

# Compare commits with your release plan

In this article, you give `shipnotes` the list of planned tickets. `shipnotes` then shows the differences between the plan and the commits.

:::info[Terms in this article]

- **Range**: the commits that one set of release notes describes.
- **Ticket**: a Jira issue.
- **JQL**: the query language of Jira.
- **Release list**: the tickets that you planned for the release.
- **Missing ticket**: a ticket on the release list that no commit in the range names. With `--workdir`, only the commits of the selected folders count.
- **Outside release**: a commit with a ticket that is not on the release list.

:::

## Prerequisites

- `shipnotes` is connected to Jira. Read [Show Jira tickets](jira.md).

## Understand the two differences

Your plan and your commits can be different in two ways:

| | A commit names the ticket | No commit names the ticket |
|---|---|---|
| **On the release list** | Correct | **Missing ticket**: planned, but there is no work |
| **Not on the release list** | **Outside release**: work that you did not plan | Not in the release notes |

## Example: find both differences

The release list for version 1.1.0 contains the tickets `PROJ-1`, `PROJ-2`, and `PROJ-9`. These are the commits in the range:

```text title="Example commits"
b0e7ee9 PROJ-1 Add login form
438008c PROJ-2 Stop crash on empty cart
d34e998 PROJ-3 Add dark theme
7f8d5c8 Update the logo
```

In this config, `jira.filter.jql` selects the release list. The first routing rule finds commits outside the release:

```yaml title=".shipnotes.yml"
# yaml-language-server: $schema=https://raw.githubusercontent.com/alexander-danilenko/shipnotes/master/schema/shipnotes.schema.json

jira:
  enabled: true
  base_url: https://acme.atlassian.net
  email: ${JIRA_EMAIL}
  token: ${JIRA_API_TOKEN}
  filter:
    jql: fixVersion = "1.1.0"

groups:
  - name: Changes
  - name: Outside Release

routing:
  - ticket_filter_match: false
    actions:
      - add_group: Outside Release
      - break

  - subject: /./
    actions:
      - add_group: Changes
```

`shipnotes` writes this file:

```markdown title="SHIPNOTES.md"
## Changelog

### Changes

- `b0e7ee9` PROJ-1 Add login form by `Jane Smith`
- `438008c` PROJ-2 Stop crash on empty cart by `Jane Smith`
- `7f8d5c8` Update the logo by `Jane Smith`

### Outside Release

- `d34e998` PROJ-3 Add dark theme by `Jane Smith`

## Missing tickets

- [PROJ-9](https://acme.atlassian.net/browse/PROJ-9) - Document the API
```

- `PROJ-3` has a commit, but it is not on the release list. Your rule puts it in "Outside Release".
- `PROJ-9` is on the release list, but it has no commit. `shipnotes` adds the section "Missing tickets" without a rule.
- `Update the logo` has no ticket, so the first rule does not match it.

## What happens without a query

`jira.filter.jql` is optional. The query does not remove commits from the release notes. It only marks the tickets.

| Query | `ticket_filter_match: false` matches | Missing tickets |
|---|---|---|
| No query | No commit | None |
| The query returns tickets | Commits with a ticket that is not on the release list | Tickets on the release list without a commit |
| The query returns no tickets | Every commit with a ticket. `shipnotes` prints a warning. | None |

:::tip

To select the next version automatically, use this query. Replace `PROJ` with the key of your project:

`fixVersion = earliestUnreleasedVersion(PROJ)`

:::

## Next step

[Choose the output format](output.md)
