---
description: All keys in the JSON output of shipnotes. A Markdown template reads the same keys.
---

# JSON output

This article lists the keys in the file that `shipnotes --format=json` writes. A Markdown template can show each of these values.

:::info[Terms in this article]

- **Range**: the commits that one set of release notes describes.
- **Hash**: the ID of a commit.
- **Skipped commit**: a commit that a routing rule left out of the release notes.
- **Shipped ref**: the branch or tag that contains your released work.

:::

## The pattern: a map and its order

Most of the data uses the same pattern. A map contains the details, and a list with `_order` in its name contains the order:

```json
{
  "commits": {
    "36a4a957b8e5c187c0aaa3a2fe2d3021af25eaa4": { "topic": "feat: add login form" }
  },
  "commits_order": ["36a4a957b8e5c187c0aaa3a2fe2d3021af25eaa4"]
}
```

If one item names a different item, it uses the key of that item. For example, a commit has a list `tickets` with ticket keys. You find the details of each ticket in the map `tickets`.

## Keys at the top level

| Key | What it contains |
|---|---|
| `generated_at` | The date and time of the run. |
| `repository_url` | The address of the GitHub repository. |
| `run` | How `shipnotes` selected the commits: the range start, the range end, the shipped ref, the Jira query, and the folders. |
| `commits`, `commits_order` | The commits in the release notes, from old to new. |
| `skipped_commits`, `skipped_commits_order` | The skipped commits. |
| `groups`, `groups_order` | The groups that contain commits. |
| `ungrouped` | The hashes of the commits in no group. |
| `rules`, `rules_order` | The routing rules, and the commits that each rule matched. |
| `tickets`, `tickets_order` | The Jira tickets, from old to new. |
| `projects`, `projects_order` | The Jira projects of the tickets. |
| `ticket_fields_order` | The names from `jira.fields`. |
| `missing_tickets` | The keys of planned tickets without a commit. |
| `gate_failures` | The reasons that the release gate failed. |

## Keys of the run

| Key | What it contains |
|---|---|
| `range_start`, `range_end` | The two ends of the range. |
| `shipped_ref` | The shipped ref, and where `shipnotes` found its name. |
| `remote` | The value of `git.remote`. |
| `jira_filter_jql` | The Jira query. |
| `workdirs` | The folders from [`--workdir`](range.md#select-commits-by-folder). |
| `commits_in_range` | The number of commits in the range. |
| `commits_filtered_out` | The number of commits that change no file in the folders. |
| `commits_selected` | The number of the other commits: the commits in the release notes and the skipped commits. |

Without `--workdir`, the list `workdirs` is empty and `commits_filtered_out` is `0`.

## Keys of a commit

| Key | What it contains |
|---|---|
| `hash`, `short_hash` | The full hash, and its first 7 characters. |
| `url` | The address of the commit on GitHub. |
| `topic` | The first line of the commit message. |
| `body` | The full commit message. |
| `authors` | A list of names: the author, and then the co-authors. |
| `groups` | The names of its groups. |
| `tags` | The tags from your routing rules. |
| `tickets` | The keys of its tickets. |
| `pull_requests` | A list. Each item has a `number` and a `url`. |
| `routed_by` | The rules that matched the commit, and what each rule did. |
| `already_shipped` | `true` if the change was in an earlier release. |
| `shipped_evidence` | The reasons that the commit counts as already shipped. Each reason names a different commit and its `location`. The value `filtered_out` means that `--workdir` left that commit out. |

## Keys of a group

| Key | What it contains |
|---|---|
| `commits` | The hashes of its commits. |
| `tickets` | A map from each ticket key to the hashes of its commits in this group. |
| `tickets_order` | The keys of its tickets, in order. |

## Keys of a ticket

| Key | What it contains |
|---|---|
| `key` | The ticket key, such as `PROJ-1`. |
| `title` | The title of the ticket. |
| `status` | The status, such as "Done". |
| `project` | The key of its project. |
| `created_at` | The date and time of its creation. |
| `url` | The address of the ticket in Jira. |
| `commits` | The hashes of its commits. |
| `tags` | The tags of its commits. |
| `fields` | The values of the fields in `jira.fields`. |
| `match_filter` | `true` if the ticket is on the release list, or if there is no Jira query. |
| `missing_in_range` | `true` if the ticket is planned but has no commit. |

## Keys of a gate failure

| Key | What it contains |
|---|---|
| `check` | What found the failure: `rule`, `ungrouped`, or `missing_tickets`. |
| `reason` | The reason, as a text. |
| `commit` | The hash of the commit, or an empty text. |
| `ticket` | The key of the ticket, or an empty text. |

## Empty values

`shipnotes` always writes every key. If there is no value, the text is empty (`""`), the list is empty (`[]`), or the map is empty (`{}`). A template can thus test a value with `{% if commit.url %}`.

## Read the schema

The [JSON Schema](https://github.com/alexander-danilenko/shipnotes/blob/master/schema/shipnotes-output.schema.json) describes each key, also the keys inside `run`, `rules`, `routed_by`, and `shipped_evidence`.
