---
description: Look up each word that has a special meaning in the shipnotes documentation.
---

# Terms

This article explains each word that has a special meaning in `shipnotes`. Each word has only one meaning in this documentation.

## Commits and the range

| Term | Meaning |
|---|---|
| **Ref** | A name that git accepts for a commit: a hash, a branch, a tag, or `HEAD~3`. |
| **Release tag** | A git tag that marks a release, such as `v1.0.0`. |
| **Range** | The commits that one set of release notes describes. The range starts after a ref and ends at `HEAD`, your current commit. |
| **Range start** | The ref that the range starts after. That commit is not in the range. |
| **Filtered-out commit** | A commit in the range that changes no file in the folders from `--workdir`. The release notes only count it. |
| **Subject** | The first line of a commit message. |
| **Body** | The full commit message. It includes the subject. |

## Config

| Term | Meaning |
|---|---|
| **Config** | The settings for `shipnotes`. They are in the file `.shipnotes.yml`. |
| **Config key** | One setting, written with dots. For example, `jira.enabled` is the key `enabled` in the section `jira`. |
| **Config template** | A config that is ready to use. `shipnotes init` writes it for you. |
| **Override** | A value that replaces a config key for one run. |

## Grouping

| Term | Meaning |
|---|---|
| **Group** | A section of the release notes, such as "Features". A commit can be in more than one group. |
| **Ungrouped** | The section for commits that no rule puts in a group. |
| **Routing rule** | One rule in the config. It has conditions and actions. |
| **Condition** | A test on a commit. For example: the subject starts with `feat`. |
| **Action** | What a rule does with a commit that matches. For example: put it in a group. |
| **Tag** | A label that a rule adds to a commit, such as `security`. It is not a git tag. |
| **Skipped commit** | A commit that a rule left out of the release notes. The JSON output still lists it. |

## Work that already shipped

| Term | Meaning |
|---|---|
| **Already shipped** | A commit in the range whose change was in an earlier release. |
| **Shipped ref** | The branch or tag that contains your released work. `shipnotes` searches it for evidence. |
| **Shipped evidence** | The reason that a commit counts as already shipped. |

## Jira

| Term | Meaning |
|---|---|
| **Ticket** | A Jira issue. |
| **Ticket key** | The name of a ticket, such as `PROJ-123`. |
| **JQL** | The query language of Jira. |
| **Release list** | The tickets that you planned for the release. A JQL query selects them. |
| **Missing ticket** | A ticket on the release list that no commit in the range names. With `--workdir`, only the commits of the selected folders count. |
| **Outside release** | A commit with a ticket that is not on the release list. |
| **Ticket field** | One value of a ticket that you ask `shipnotes` to load, such as the fix version. |

## Output

| Term | Meaning |
|---|---|
| **Release notes** | The Markdown file or the JSON file that `shipnotes` writes. |
| **Gather** | The first half of a run. `shipnotes` reads git and Jira, and groups the commits. |
| **Render** | The second half of a run. `shipnotes` changes the gathered facts into text. |
| **Markdown template** | A text with placeholders that sets the layout of the Markdown file. |
| **Preprocessor** | A step that changes references in the commit text into links. |

:::caution

"Template" has two meanings in other tools. This documentation always says **config template** for a ready config, and **Markdown template** for a layout.

:::

## Release gate

| Term | Meaning |
|---|---|
| **Release gate** | The check that tells your CI pipeline if the release breaks one of your rules. |
| **Gate failure** | One reason that the release gate failed. |
| **Fail check** | A check on all commits in the release notes, such as "no commit is ungrouped". |
| **Exit code** | The number that a command returns when it ends. Your CI pipeline reads it. |

## Next step

[Configure `shipnotes`](configuration.md)
