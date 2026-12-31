---
description: Compare the results of all shipnotes Markdown templates for the same release data.
---

# Template examples

This article shows three layouts for the same release data. Each layout has its template first and its result directly after it.

:::info[Terms in this article]

- **Markdown template**: a text with placeholders that sets the layout of the Markdown file.
- **Config template**: a config that is ready to use. `shipnotes init` writes it.
- **Group**: a section of the release notes, such as "Features".
- **Ticket**: a Jira issue.

:::

## Compare the layouts

| Layout | What it shows | Where `shipnotes` uses it |
|---|---|---|
| [Layout 1](#layout-1-one-line-for-each-commit) | One line for each commit | The built-in template, and the config templates `conventional` and `example` |
| [Layout 2](#layout-2-commits-below-their-ticket) | Each ticket, with its commits below it | The config templates `jira_simple` and `jira_conventional` |
| [Layout 3](#layout-3-a-short-list) | A short list without links | The example in [Write a Markdown template](templates.md) |

## The release data

All layouts use this data:

| Commit | Group | Ticket |
|---|---|---|
| `aaaaaaa` add login form | Features | `PROJ-1` |
| `bbbbbbb` fix crash on empty cart | Fixes | `PROJ-2` |
| `ccccccc` fix login typo | Fixes | `PROJ-1` |
| `ddddddd` fix flaky upload test | Fixes | None |
| `eeeeeee` wip | None | None |

The ticket `PROJ-9` was planned for the release, but it has no commit. Thus, it is a missing ticket.

<details>
<summary>Show the data as JSON</summary>

```json title="SHIPNOTES.json"
{
  "$schema": "https://raw.githubusercontent.com/alexander-danilenko/shipnotes/master/schema/shipnotes-output.schema.json",
  "generated_at": "2026-12-08T10:30:00Z",
  "repository_url": "https://github.com/acme/widgets",
  "run": {
    "range_start": {
      "ref": "v1.0.0",
      "hash": "9999999aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
      "source": "newest_tag"
    },
    "range_end": {
      "ref": "HEAD",
      "hash": "eeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee"
    },
    "shipped_ref": {
      "ref": "origin/main",
      "source": "default_branch"
    },
    "remote": "",
    "jira_filter_jql": "fixVersion = 1.2.0",
    "workdirs": [],
    "commits_in_range": 5,
    "commits_filtered_out": 0,
    "commits_selected": 5
  },
  "commits": {
    "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa": {
      "hash": "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
      "short_hash": "aaaaaaa",
      "url": "https://github.com/acme/widgets/commit/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
      "topic": "PROJ-1: add login form",
      "body": "PROJ-1: add login form",
      "authors": [
        "Jane Smith"
      ],
      "groups": [
        "Features"
      ],
      "tags": [
        "ui",
        "breaking"
      ],
      "tickets": [
        "PROJ-1"
      ],
      "pull_requests": [],
      "routed_by": [
        {
          "rule": "routing[0]",
          "added_groups": [
            "Features"
          ],
          "added_tags": [],
          "added_failures": [],
          "stopped": false
        },
        {
          "rule": "routing[2]",
          "added_groups": [],
          "added_tags": [
            "ui"
          ],
          "added_failures": [],
          "stopped": false
        },
        {
          "rule": "routing[3]",
          "added_groups": [],
          "added_tags": [
            "breaking"
          ],
          "added_failures": [],
          "stopped": false
        }
      ],
      "already_shipped": false,
      "shipped_evidence": []
    },
    "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb": {
      "hash": "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
      "short_hash": "bbbbbbb",
      "url": "https://github.com/acme/widgets/commit/bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
      "topic": "PROJ-2: fix crash on empty cart",
      "body": "PROJ-2: fix crash on empty cart",
      "authors": [
        "Bob"
      ],
      "groups": [
        "Fixes"
      ],
      "tags": [
        "breaking"
      ],
      "tickets": [
        "PROJ-2"
      ],
      "pull_requests": [],
      "routed_by": [
        {
          "rule": "routing[1]",
          "added_groups": [
            "Fixes"
          ],
          "added_tags": [],
          "added_failures": [],
          "stopped": false
        },
        {
          "rule": "routing[3]",
          "added_groups": [],
          "added_tags": [
            "breaking"
          ],
          "added_failures": [],
          "stopped": false
        }
      ],
      "already_shipped": false,
      "shipped_evidence": []
    },
    "cccccccccccccccccccccccccccccccccccccccc": {
      "hash": "cccccccccccccccccccccccccccccccccccccccc",
      "short_hash": "ccccccc",
      "url": "https://github.com/acme/widgets/commit/cccccccccccccccccccccccccccccccccccccccc",
      "topic": "PROJ-1: fix login typo",
      "body": "PROJ-1: fix login typo",
      "authors": [
        "Jane Smith",
        "Bob"
      ],
      "groups": [
        "Fixes"
      ],
      "tags": [
        "ui"
      ],
      "tickets": [
        "PROJ-1"
      ],
      "pull_requests": [],
      "routed_by": [
        {
          "rule": "routing[1]",
          "added_groups": [
            "Fixes"
          ],
          "added_tags": [],
          "added_failures": [],
          "stopped": false
        },
        {
          "rule": "routing[2]",
          "added_groups": [],
          "added_tags": [
            "ui"
          ],
          "added_failures": [],
          "stopped": false
        }
      ],
      "already_shipped": false,
      "shipped_evidence": []
    },
    "dddddddddddddddddddddddddddddddddddddddd": {
      "hash": "dddddddddddddddddddddddddddddddddddddddd",
      "short_hash": "ddddddd",
      "url": "https://github.com/acme/widgets/commit/dddddddddddddddddddddddddddddddddddddddd",
      "topic": "fix flaky upload test",
      "body": "fix flaky upload test",
      "authors": [
        "Bob"
      ],
      "groups": [
        "Fixes"
      ],
      "tags": [],
      "tickets": [],
      "pull_requests": [],
      "routed_by": [
        {
          "rule": "routing[1]",
          "added_groups": [
            "Fixes"
          ],
          "added_tags": [],
          "added_failures": [],
          "stopped": false
        }
      ],
      "already_shipped": false,
      "shipped_evidence": []
    },
    "eeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee": {
      "hash": "eeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee",
      "short_hash": "eeeeeee",
      "url": "https://github.com/acme/widgets/commit/eeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee",
      "topic": "wip",
      "body": "wip",
      "authors": [
        "Jane Smith"
      ],
      "groups": [],
      "tags": [],
      "tickets": [],
      "pull_requests": [],
      "routed_by": [],
      "already_shipped": false,
      "shipped_evidence": []
    }
  },
  "commits_order": [
    "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
    "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
    "cccccccccccccccccccccccccccccccccccccccc",
    "dddddddddddddddddddddddddddddddddddddddd",
    "eeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee"
  ],
  "skipped_commits": {},
  "skipped_commits_order": [],
  "groups": {
    "Features": {
      "commits": [
        "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
      ],
      "tickets": {
        "PROJ-1": [
          "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
        ]
      },
      "tickets_order": [
        "PROJ-1"
      ]
    },
    "Fixes": {
      "commits": [
        "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
        "cccccccccccccccccccccccccccccccccccccccc",
        "dddddddddddddddddddddddddddddddddddddddd"
      ],
      "tickets": {
        "PROJ-1": [
          "cccccccccccccccccccccccccccccccccccccccc"
        ],
        "PROJ-2": [
          "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
        ]
      },
      "tickets_order": [
        "PROJ-1",
        "PROJ-2"
      ]
    }
  },
  "groups_order": [
    "Features",
    "Fixes"
  ],
  "ungrouped": [
    "eeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee"
  ],
  "rules": {
    "routing[0]": {
      "id": "routing[0]",
      "name": "",
      "index": 0,
      "actions": [
        {
          "kind": "add_group",
          "group": "Features",
          "tag": "",
          "reason": ""
        }
      ],
      "commits": [
        "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
      ],
      "skipped_commits": []
    },
    "routing[1]": {
      "id": "routing[1]",
      "name": "",
      "index": 1,
      "actions": [
        {
          "kind": "add_group",
          "group": "Fixes",
          "tag": "",
          "reason": ""
        }
      ],
      "commits": [
        "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
        "cccccccccccccccccccccccccccccccccccccccc",
        "dddddddddddddddddddddddddddddddddddddddd"
      ],
      "skipped_commits": []
    },
    "routing[2]": {
      "id": "routing[2]",
      "name": "",
      "index": 2,
      "actions": [
        {
          "kind": "tag",
          "group": "",
          "tag": "ui",
          "reason": ""
        }
      ],
      "commits": [
        "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
        "cccccccccccccccccccccccccccccccccccccccc"
      ],
      "skipped_commits": []
    },
    "routing[3]": {
      "id": "routing[3]",
      "name": "",
      "index": 3,
      "actions": [
        {
          "kind": "tag",
          "group": "",
          "tag": "breaking",
          "reason": ""
        }
      ],
      "commits": [
        "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
        "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
      ],
      "skipped_commits": []
    }
  },
  "rules_order": [
    "routing[0]",
    "routing[1]",
    "routing[2]",
    "routing[3]"
  ],
  "projects": {
    "PROJ": {
      "key": "PROJ",
      "title": "Project",
      "tickets": [
        "PROJ-1",
        "PROJ-2",
        "PROJ-9"
      ]
    }
  },
  "projects_order": [
    "PROJ"
  ],
  "tickets": {
    "PROJ-1": {
      "key": "PROJ-1",
      "project": "PROJ",
      "title": "Login page",
      "status": "Done",
      "created_at": "2026-11-01T09:00:00Z",
      "url": "https://acme.atlassian.net/browse/PROJ-1",
      "match_filter": true,
      "missing_in_range": false,
      "commits": [
        "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
        "cccccccccccccccccccccccccccccccccccccccc"
      ],
      "tags": [
        "ui",
        "breaking"
      ],
      "fields": {}
    },
    "PROJ-2": {
      "key": "PROJ-2",
      "project": "PROJ",
      "title": "Checkout crash",
      "status": "Done",
      "created_at": "2026-11-02T09:00:00Z",
      "url": "https://acme.atlassian.net/browse/PROJ-2",
      "match_filter": true,
      "missing_in_range": false,
      "commits": [
        "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
      ],
      "tags": [
        "breaking"
      ],
      "fields": {}
    },
    "PROJ-9": {
      "key": "PROJ-9",
      "project": "PROJ",
      "title": "Document the API",
      "status": "In Progress",
      "created_at": "2026-11-20T08:30:00Z",
      "url": "https://acme.atlassian.net/browse/PROJ-9",
      "match_filter": true,
      "missing_in_range": true,
      "commits": [],
      "tags": [],
      "fields": {}
    }
  },
  "tickets_order": [
    "PROJ-1",
    "PROJ-2",
    "PROJ-9"
  ],
  "ticket_fields_order": [],
  "missing_tickets": [
    "PROJ-9"
  ],
  "gate_failures": []
}
```

</details>

## Layout 1: One line for each commit

Each commit is one line with its link, its authors, and its tags. After the groups, this layout shows the commits without a group and the missing tickets.

```django title="Template of layout 1"
{#-
  The built-in release notes template. It reads the same data that
  --format=json writes; schema/shipnotes-output.schema.json describes every key.
  With no group in groups_order, the commits are one flat list with no headings.
-#}

{%- macro commit_line(commit) -%}
- {% if commit.url %}[`{{ commit.short_hash }}`]({{ commit.url }}){% else %}`{{ commit.short_hash }}`{% endif %} {{ commit.topic }}
  {%- if commit.authors %} by `{{ commit.authors | join(", ") }}`{% endif %}
  {%- for tag in commit.tags %} <kbd>{{ tag }}</kbd>{% endfor %}
{%- endmacro -%}

## Changelog

{%- for group_name in groups_order %}
  {%- set group = groups[group_name] %}

### {{ group_name }}
{% for commit_hash in group.commits %}
  {%- set commit = commits[commit_hash] %}
{{ commit_line(commit) }}
{%- endfor %}
{%- endfor %}

{%- if ungrouped %}
  {%- if groups_order %}

### Ungrouped
  {%- endif %}
{% for commit_hash in ungrouped %}
  {%- set commit = commits[commit_hash] %}
{{ commit_line(commit) }}
{%- endfor %}
{%- endif %}

{%- if missing_tickets %}

## Missing tickets
{% for ticket_key in missing_tickets %}
  {%- set ticket = tickets[ticket_key] %}
- [{{ ticket.key }}]({{ ticket.url }}) - {{ ticket.title }}
{%- endfor %}
{%- endif %}
```

The template of layout 1 gives this result:

```markdown title="Result of layout 1"
## Changelog

### Features

- [`aaaaaaa`](https://github.com/acme/widgets/commit/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa) PROJ-1: add login form by `Jane Smith` <kbd>ui</kbd> <kbd>breaking</kbd>

### Fixes

- [`bbbbbbb`](https://github.com/acme/widgets/commit/bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb) PROJ-2: fix crash on empty cart by `Bob` <kbd>breaking</kbd>
- [`ccccccc`](https://github.com/acme/widgets/commit/cccccccccccccccccccccccccccccccccccccccc) PROJ-1: fix login typo by `Jane Smith, Bob` <kbd>ui</kbd>
- [`ddddddd`](https://github.com/acme/widgets/commit/dddddddddddddddddddddddddddddddddddddddd) fix flaky upload test by `Bob`

### Ungrouped

- [`eeeeeee`](https://github.com/acme/widgets/commit/eeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee) wip by `Jane Smith`

## Missing tickets

- [PROJ-9](https://acme.atlassian.net/browse/PROJ-9) - Document the API
```

:::note

The config template `conventional` contains a shorter version of this template. The result is the same if your config has groups.

:::

## Layout 2: Commits below their ticket

Each group lists its tickets. The commits of a ticket are below the ticket. Commits without a ticket are at the end of the group.

`PROJ-1` has commits in two groups, so it is in both groups.

```django title="Template of layout 2"
{#-
  Release notes grouped by Jira ticket. Under each group, every ticket is
  listed once with its commits from that group; commits without a ticket
  follow. The data is the same that --format=json writes, and
  schema/shipnotes-output.schema.json describes every key.
-#}

{%- macro commit_line(commit) -%}
- {% if commit.url %}[`{{ commit.short_hash }}`]({{ commit.url }}){% else %}`{{ commit.short_hash }}`{% endif %} {{ commit.topic }}
  {%- if commit.authors %} by `{{ commit.authors | join(", ") }}`{% endif %}
  {%- for tag in commit.tags %} <kbd>{{ tag }}</kbd>{% endfor %}
{%- endmacro -%}

{%- macro ticket_line(ticket) -%}
- [{{ ticket.key }}]({{ ticket.url }}) - {{ ticket.title }}
{%- endmacro -%}

## Changelog

{%- for group_name in groups_order %}
  {%- set group = groups[group_name] %}

### {{ group_name }}
{% for ticket_key in group.tickets_order %}
  {%- set ticket = tickets[ticket_key] %}
  {%- set ticket_commits = group.tickets[ticket_key] %}
{{ ticket_line(ticket) }}
  {%- for commit_hash in ticket_commits %}
    {%- set commit = commits[commit_hash] %}
  {{ commit_line(commit) }}
  {%- endfor %}
{%- endfor %}

{%- for commit_hash in group.commits %}
  {%- set commit = commits[commit_hash] %}
  {%- if not commit.tickets %}
{{ commit_line(commit) }}
  {%- endif %}
{%- endfor %}
{%- endfor %}

{%- if ungrouped %}

### Ungrouped
{% for commit_hash in ungrouped %}
  {%- set commit = commits[commit_hash] %}
{{ commit_line(commit) }}
{%- endfor %}
{%- endif %}

{%- if missing_tickets %}

## Missing tickets
{% for ticket_key in missing_tickets %}
  {%- set ticket = tickets[ticket_key] %}
{{ ticket_line(ticket) }}
{%- endfor %}
{%- endif %}
```

The template of layout 2 gives this result:

```markdown title="Result of layout 2"
## Changelog

### Features

- [PROJ-1](https://acme.atlassian.net/browse/PROJ-1) - Login page
  - [`aaaaaaa`](https://github.com/acme/widgets/commit/aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa) PROJ-1: add login form by `Jane Smith` <kbd>ui</kbd> <kbd>breaking</kbd>

### Fixes

- [PROJ-1](https://acme.atlassian.net/browse/PROJ-1) - Login page
  - [`ccccccc`](https://github.com/acme/widgets/commit/cccccccccccccccccccccccccccccccccccccccc) PROJ-1: fix login typo by `Jane Smith, Bob` <kbd>ui</kbd>
- [PROJ-2](https://acme.atlassian.net/browse/PROJ-2) - Checkout crash
  - [`bbbbbbb`](https://github.com/acme/widgets/commit/bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb) PROJ-2: fix crash on empty cart by `Bob` <kbd>breaking</kbd>
- [`ddddddd`](https://github.com/acme/widgets/commit/dddddddddddddddddddddddddddddddddddddddd) fix flaky upload test by `Bob`

### Ungrouped

- [`eeeeeee`](https://github.com/acme/widgets/commit/eeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeeee) wip by `Jane Smith`

## Missing tickets

- [PROJ-9](https://acme.atlassian.net/browse/PROJ-9) - Document the API
```

## Layout 3: A short list

This layout shows only the text and the authors of each commit. It does not show commits without a group or missing tickets.

```django title="Template of layout 3"
# Release notes

{%- for group_name in groups_order %}
  {%- set group = groups[group_name] %}

## {{ group_name }}
{% for commit_hash in group.commits %}
  {%- set commit = commits[commit_hash] %}
- {{ commit.topic }} by {{ commit.authors | join(", ") }}
{%- endfor %}
{%- endfor %}
```

The template of layout 3 gives this result:

```markdown title="Result of layout 3"
# Release notes

## Features

- PROJ-1: add login form by Jane Smith

## Fixes

- PROJ-2: fix crash on empty cart by Bob
- PROJ-1: fix login typo by Jane Smith, Bob
- fix flaky upload test by Bob
```

## Use one of these templates

1. Copy the template to the key `markdown.template` in your config.
2. Indent each line of the template, as in [Write a Markdown template](templates.md).

To try a template before you copy it, read [Test a Markdown template](test-template.md).

## Next step

[Test a Markdown template](test-template.md)
