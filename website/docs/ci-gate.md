---
description: Use the release gate to stop a CI pipeline if a release breaks one of your rules.
---

# Stop a bad release in CI

In this article, you configure the release gate. Your CI pipeline can then stop a release that breaks one of your rules.

:::info[Terms in this article]

- **Release gate**: the check that tells your CI pipeline if the release breaks one of your rules.
- **Gate failure**: one reason that the release gate failed.
- **Exit code**: the number that a command returns when it ends.
- **Routing rule**: a rule in the config with conditions and actions for commits.
- **Range**: the commits that one set of release notes describes.

:::

## How the release gate works

1. `shipnotes` writes the release notes, as in every run.
2. `shipnotes` looks for gate failures and prints each one.
3. If there is one or more gate failures, `shipnotes` returns the exit code `2`.

The release notes are always complete, also if the release gate fails. You can save them and read why the release stopped.

## Select what to check

There are two types of checks:

| Type | It checks | Where you write it |
|---|---|---|
| Fail check | All commits in the release notes | The list `fail_on` |
| `fail` action | One commit | A routing rule |

### Check all commits

`fail_on` can contain these two checks:

| Check | The release gate fails if |
|---|---|
| `ungrouped` | A commit is in no group. |
| `missing_tickets` | A ticket that you planned for the release has no commit. This check needs a [release list](release-list.md). |

With [`--workdir`](range.md#select-commits-by-folder), these checks look only at the commits of the selected folders.

This config fails if a commit is in no group:

```yaml title=".shipnotes.yml"
# yaml-language-server: $schema=https://raw.githubusercontent.com/alexander-danilenko/shipnotes/master/schema/shipnotes.schema.json

fail_on: [ungrouped]

groups:
  - name: Breaking Changes
  - name: Features
  - name: Fixes

routing:
  - subject: /^merge /i
    actions: [skip]

  - subject: '/^[a-z]+(\([^)]*\))?!:/i'
    actions:
      - add_group: Breaking Changes

  - subject: /^feat/i
    actions:
      - add_group: Features

  - subject: /^fix/i
    actions:
      - add_group: Fixes
```

If the range contains the commit `update the logo`, no rule matches it. `shipnotes` prints this message and returns the exit code `2`:

```text title="Terminal"
🚫 Release gate failed (1)
   commit is in no group: d2db675 update the logo
```

### Check one commit

The action `fail` makes the release gate fail for each commit that a rule matches. Write the reason after `fail`.

This config does not permit a breaking change:

```yaml title=".shipnotes.yml"
# yaml-language-server: $schema=https://raw.githubusercontent.com/alexander-danilenko/shipnotes/master/schema/shipnotes.schema.json

routing:
  - subject: '/^[a-z]+(\([^)]*\))?!:/i'
    actions:
      - fail: breaking change in a minor release
```

If the range contains the commit `feat!: remove the old API`, `shipnotes` prints this message:

```text title="Terminal"
🚫 Release gate failed (1)
   breaking change in a minor release: 2ae8125 feat!: remove the old API
```

- `fail` does not stop the rules. `shipnotes` continues with the next action.
- If a later rule has the action `skip`, the commit stays in the release notes. You can always see the commit that stopped the release.

## Use the release gate in a pipeline

Your pipeline reads the exit code:

| Exit code | Meaning | `shipnotes` wrote the release notes |
|---|---|---|
| `0` | No failure | Yes |
| `1` | An error, such as an error in the config | No |
| `2` | The release gate failed | Yes |

Most CI systems stop when a command returns a number that is not `0`. In that case, one line is sufficient:

```bash
shipnotes -o SHIPNOTES.md
```

To print a different message for each exit code, use this script:

```bash
shipnotes -o SHIPNOTES.md; code=$?
if [ "$code" -eq 2 ]; then echo "The release gate failed"; exit 1; fi
if [ "$code" -ne 0 ]; then echo "shipnotes stopped with an error"; exit "$code"; fi
```

:::important

Many CI systems download only the newest commit. `shipnotes` needs the full history and the tags. In GitHub Actions, set `fetch-depth: 0` in the step `actions/checkout`.

:::

## Turn off the fail checks for one run

This command ignores the list `fail_on`:

```bash
shipnotes --fail_on='[]'
```

The action `fail` in a routing rule still works.

## Next step

[Use `shipnotes` in GitHub Actions](github-actions.md)
