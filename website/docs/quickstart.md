---
description: Create a config file and write your first release notes in three steps.
---

# Quickstart: Write your first release notes

In this quickstart, you create a config file, run `shipnotes`, and read the result.

:::info[Terms in this article]

- **Config**: the file `.shipnotes.yml`. It tells `shipnotes` how to group your commits.
- **Config template**: a config that is ready to use. `shipnotes` has four of them.
- **Release tag**: a git tag that marks a release, such as `v1.0.0`.

:::

## Prerequisites

- [`shipnotes`](install.md) is installed.
- You have a git repository with some commits after a release tag.

## Step 1: Create the config

1. Open a terminal in the root folder of your repository.
2. Select the config template that is nearest to your commit messages:

   | Config template | Your commit messages look like this | Uses Jira |
   |---|---|---|
   | `conventional` | `feat: add login form` | No |
   | `jira_simple` | `PROJ-123 Add login form` | Yes |
   | `jira_conventional` | `feat(PROJ-123): add login form` | Yes |
   | `example` | A demo with most config keys | Yes |

3. Run `shipnotes init` with that name. This quickstart uses `conventional`:

   ```bash
   shipnotes init conventional
   ```

`shipnotes` writes the file `.shipnotes.yml`. If the file exists, `shipnotes` stops and does not change it.

:::note

The other three config templates connect to Jira, so they need an account and a token. To use one of them, read [Show Jira tickets](jira.md) first.

:::

## Step 2: Write the release notes

Run `shipnotes` with your last release tag. Replace `v1.0.0` with your tag:

```bash
shipnotes v1.0.0
```

`shipnotes` reads the commits after `v1.0.0` and writes the file `SHIPNOTES.md`.

## Step 3: Read the result

For example, a repository has these commits after `v1.0.0`:

```text title="Example commits"
36a4a95 feat: add login form
4959da8 fix: stop crash on empty cart
4bf51ea Merge branch 'login'
2ae8125 feat!: remove the old API
d2db675 update the logo
```

With the `conventional` config template, `shipnotes` writes this file:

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

Compare the two lists:

- The commit `feat!: remove the old API` is in two sections, because two rules match it.
- The merge commit is not in the file, because a rule leaves it out.
- The commit `update the logo` is under "Ungrouped", because no rule puts it in a section.

If your repository is on GitHub, each commit hash is also a link.

## Step 4: Share the config

Commit `.shipnotes.yml`, so that your team uses the same rules.

## Next step

[How `shipnotes` works](how-it-works.md)
