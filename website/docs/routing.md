---
description: Use groups and routing rules to put each commit in the correct section.
---

# Group commits

In this article, you define the sections of your release notes and write the rules that fill them.

:::info[Terms in this article]

- **Group**: a section of the release notes, such as "Features".
- **Routing rule**: a rule in the config with conditions and actions.
- **Condition**: a test on a commit.
- **Action**: what the rule does with a commit that matches.
- **Subject**: the first line of a commit message.

:::

## Example: three groups and four rules

The examples in this article use these commits:

```text title="Example commits"
36a4a95 feat: add login form
4959da8 fix: stop crash on empty cart
4bf51ea Merge branch 'login'
2ae8125 feat!: remove the old API
d2db675 update the logo
```

This config has three groups and four routing rules:

```yaml title=".shipnotes.yml"
# yaml-language-server: $schema=https://raw.githubusercontent.com/alexander-danilenko/shipnotes/master/schema/shipnotes.schema.json

groups:
  - name: Breaking Changes
  - name: Features
  - name: Fixes

routing:
  # Rule №1: leave out merge commits.
  - subject: /^merge /i
    actions: [skip]

  # Rule №2: a "!" before the colon marks a breaking change.
  - subject: '/^[a-z]+(\([^)]*\))?!:/i'
    actions:
      - add_group: Breaking Changes

  # Rule №3
  - subject: /^feat/i
    actions:
      - add_group: Features

  # Rule №4
  - subject: /^fix/i
    actions:
      - add_group: Fixes
```

With this config and these commits, `shipnotes` writes this file:

```markdown title="SHIPNOTES.md"
## Changelog

### Breaking Changes

- `2ae8125` feat!: remove the old API by `Jane Smith`

### Features

- `36a4a95` feat: add login form by `Jane Smith`
- `2ae8125` feat!: remove the old API by `Jane Smith`

### Fixes

- `4959da8` fix: stop crash on empty cart by `Jane Smith`

### Ungrouped

- `d2db675` update the logo by `Jane Smith`
```

This table shows why each commit is in its place:

| Commit | Which rule matches | Result |
|---|---|---|
| `feat: add login form` | Rule №3 | Features |
| `fix: stop crash on empty cart` | Rule №4 | Fixes |
| `Merge branch 'login'` | Rule №1 | Not in the file |
| `feat!: remove the old API` | Rule №2 and rule №3 | Breaking Changes and Features |
| `update the logo` | No rule | Ungrouped |

## Define the groups

`groups` lists the sections. Their order in the config is their order in the release notes. In each group, the oldest commit is first. `shipnotes` does not show a group without commits.

"Ungrouped" is not in the list. `shipnotes` adds it after your groups if some commits have no group.

## Write the routing rules

`routing` is a list of rules. For each commit, `shipnotes` reads the rules from top to bottom.

1. `shipnotes` compares the commit with the conditions of the rule.
2. If all conditions are true, the rule matches and `shipnotes` does its actions.
3. `shipnotes` continues with the next rule, unless an action was `break` or `skip`.

As a result, more than one rule can match the same commit. A rule without conditions matches every commit.

### Conditions

These conditions test the commit:

| Condition | It is true if |
|---|---|
| `subject` | The pattern matches the first line of the commit message. |
| `body` | The pattern matches the full commit message. |
| `already_shipped` | The change was in an earlier release. Read [Find work that already shipped](already-shipped.md). |

There are also conditions that test Jira tickets. Read [Show Jira tickets](jira.md#ticket-conditions).

### Patterns

A pattern is a regular expression between two `/` characters. Letters after the second `/` change how it works:

| Letter | Effect |
|---|---|
| `i` | Ignore the difference between uppercase and lowercase. |
| `m` | `^` and `$` match at the start and the end of each line. |
| `s` | `.` also matches the end of a line. |

For example, `/^feat/i` matches a text that starts with `feat`, `Feat`, or `FEAT`.

### Actions

| Action | What it does |
|---|---|
| `add_group: <name>` | Puts the commit in a group. |
| `tag: <name>` | Adds a label to the commit. The label shows beside the commit. |
| `skip` | Leaves the commit out of the release notes, and stops the rules for this commit. |
| `break` | Stops the rules for this commit. `shipnotes` does not read the later rules. |
| `fail: <reason>` | Makes the release gate fail. Read [Stop a bad release in CI](ci-gate.md). |

## Combine conditions

If a rule has two conditions, both must be true. For other combinations, use `and`, `or`, and `not`:

| Word | The rule matches if |
|---|---|
| `and` | All conditions in the list are true. |
| `or` | One or more conditions in the list are true. |
| `not` | The condition is false. |

This rule matches a breaking change that the subject or the body announces:

```yaml title=".shipnotes.yml"
# yaml-language-server: $schema=https://raw.githubusercontent.com/alexander-danilenko/shipnotes/master/schema/shipnotes.schema.json

groups:
  - name: Breaking Changes

routing:
  - or:
      - subject: '/^[a-z]+(\([^)]*\))?!:/i'
      - body: /^BREAKING CHANGE:/m
    actions:
      - add_group: Breaking Changes
```

This rule matches a commit that starts with `fix`, but not with `fix(test)`:

```yaml title=".shipnotes.yml"
# yaml-language-server: $schema=https://raw.githubusercontent.com/alexander-danilenko/shipnotes/master/schema/shipnotes.schema.json

groups:
  - name: Fixes

routing:
  - subject: /^fix/i
    not:
      subject: /^fix\(test\)/i
    actions:
      - add_group: Fixes
```

## Add a tag to a commit

A tag marks a commit and does not move it to a different section. Use a tag for a property that commits in different groups can have, such as "breaking" or "security".

This config has no group for breaking changes. It adds the tag `breaking`:

```yaml title=".shipnotes.yml"
# yaml-language-server: $schema=https://raw.githubusercontent.com/alexander-danilenko/shipnotes/master/schema/shipnotes.schema.json

groups:
  - name: Features
  - name: Fixes

routing:
  - subject: /^merge /i
    actions: [skip]

  - subject: '/^[a-z]+(\([^)]*\))?!:/i'
    actions:
      - tag: breaking

  - subject: /^feat/i
    actions:
      - add_group: Features

  - subject: /^fix/i
    actions:
      - add_group: Fixes
```

With the example commits, `shipnotes` writes this file. The label is at the end of the second commit line:

```markdown title="SHIPNOTES.md"
## Changelog

### Features

- `36a4a95` feat: add login form by `Jane Smith`
- `2ae8125` feat!: remove the old API by `Jane Smith` <kbd>breaking</kbd>

### Fixes

- `4959da8` fix: stop crash on empty cart by `Jane Smith`

### Ungrouped

- `d2db675` update the logo by `Jane Smith`
```

The name of a tag can contain lowercase letters, digits, `_`, and `-`.

## Give a rule a name

A rule can have a `name`. The JSON output then uses this name for the rule. Without a name, the JSON output uses the position of the rule, such as `routing[0]`.

```yaml title=".shipnotes.yml"
# yaml-language-server: $schema=https://raw.githubusercontent.com/alexander-danilenko/shipnotes/master/schema/shipnotes.schema.json

routing:
  - name: skip_merges
    subject: /^merge /i
    actions: [skip]
```

## Next step

[Find work that already shipped](already-shipped.md)
