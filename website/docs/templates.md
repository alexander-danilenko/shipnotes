---
description: Write your own layout for the Markdown release notes, one step at a time.
---

# Write a Markdown template

In this article, you write your own layout for the Markdown file. You start with a list of commits, and then you add groups.

:::info[Terms in this article]

- **Markdown template**: a text with placeholders that sets the layout of the Markdown file. It is not a **config template**, which is a config that is ready to use.
- **Group**: a section of the release notes, such as "Features".
- **Hash**: the ID of a commit, such as `36a4a95`.

:::

You need your own Markdown template only if you want a different layout. Without one, `shipnotes` uses its built-in template.

## Learn the three parts of a template

| You write | What it does |
|---|---|
| `{{ commit.topic }}` | Shows a value. |
| `{% for … %}` … `{% endfor %}` | Repeats the text between the two tags. |
| `{# … #}` | A comment. It is not in the release notes. |

`shipnotes` copies all other text to the file without a change.

## Learn how the data is organized

The template reads the same data that `shipnotes --format=json` writes. The data uses one pattern for commits, groups, and tickets:

- A list gives the **order**. For example, `commits_order` is a list of hashes.
- A map gives the **details**. For example, `commits[commit_hash]` is one commit.

Thus, a template always does two things. It reads the list, and it gets the details of each item from the map.

## Step 1: List all commits

The examples in this article use these commits:

```text title="Example commits"
36a4a95 feat: add login form
4959da8 fix: stop crash on empty cart
4bf51ea Merge branch 'login'
2ae8125 feat!: remove the old API
d2db675 update the logo
```

This config contains a template that writes one line for each commit:

```yaml title=".shipnotes.yml"
# yaml-language-server: $schema=https://raw.githubusercontent.com/alexander-danilenko/shipnotes/master/schema/shipnotes.schema.json

markdown:
  template: |
    # Release notes
    {% for commit_hash in commits_order %}
      {%- set commit = commits[commit_hash] %}
    - {{ commit.short_hash }} {{ commit.topic }}
    {%- endfor %}
```

The template of step 1 gives this result:

```markdown title="SHIPNOTES.md"
# Release notes

- 36a4a95 feat: add login form
- 4959da8 fix: stop crash on empty cart
- 4bf51ea Merge branch 'login'
- 2ae8125 feat!: remove the old API
- d2db675 update the logo
```

The template does these things:

1. `for commit_hash in commits_order` reads the list of hashes.
2. `set commit = commits[commit_hash]` gets the details of one commit.
3. The line that starts with `-` shows two values of that commit.

## Step 2: Add a heading for each group

This config puts the commits into two groups. The template then writes a heading for each group:

```yaml title=".shipnotes.yml"
# yaml-language-server: $schema=https://raw.githubusercontent.com/alexander-danilenko/shipnotes/master/schema/shipnotes.schema.json

groups:
  - name: Features
  - name: Fixes

routing:
  - subject: /^feat/i
    actions:
      - add_group: Features
  - subject: /^fix/i
    actions:
      - add_group: Fixes

markdown:
  template: |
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

The template of step 2 gives this result:

```markdown title="SHIPNOTES.md"
# Release notes

## Features

- feat: add login form by Jane Smith
- feat!: remove the old API by Jane Smith

## Fixes

- fix: stop crash on empty cart by Jane Smith
```

The outer loop reads the groups. The inner loop reads the commits of one group. The part `| join(", ")` changes the list of authors into one text.

:::caution

This template does not show commits without a group, so `update the logo` and the merge commit are not in the result. To show them, add a loop for the list `ungrouped`. The [built-in template](template-examples.md#layout-1-one-line-for-each-commit) has this loop.

:::

## Control the empty lines

A tag that is alone on a line leaves an empty line in the result. To remove it, add a `-` to the tag:

| You write | Effect |
|---|---|
| `{%-` | Removes the spaces and the empty lines before the tag. |
| `-%}` | Removes the spaces and the empty lines after the tag. |

## Correct an error in a template

If a template uses a name that the data does not contain, `shipnotes` stops. The error message contains the line in the template. As a result, a spelling error never gives you an empty text.

## Find more information

- [JSON output](json-output.md) lists all values that a template can show.
- The template language is minijinja. Its documentation explains the [syntax](https://docs.rs/minijinja/latest/minijinja/syntax/) and the [filters](https://docs.rs/minijinja/latest/minijinja/filters/), such as `join`. `shipnotes` uses the Go version, which does not have all filters.

## Next step

[Template examples](template-examples.md)
