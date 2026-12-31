---
description: Find commits whose change was in an earlier release, and move them to their own group.
---

# Find work that already shipped

In this article, you learn how the same change can be in two releases, and how to move it to its own group.

:::info[Terms in this article]

- **Range**: the commits that one set of release notes describes.
- **Already shipped**: a commit in the range whose change was in an earlier release.
- **Shipped ref**: the branch or tag that contains your released work.
- **Routing rule**: a rule in the config that puts commits in groups.

:::

## Understand the problem

An urgent fix can ship before the other work:

1. You commit a fix on the branch `main`.
2. You copy the fix to the branch `release` with `git cherry-pick -x`.
3. You ship the branch `release`. Your users now have the fix.
4. Later, you write the release notes for `main`. The fix is in the range, so it looks like new work.

`shipnotes` finds this fix and marks it as already shipped.

## How `shipnotes` finds the commits

`shipnotes` looks for evidence in git. There are three types:

| Evidence | Where it is |
|---|---|
| A commit on the shipped ref names the original commit. | `git cherry-pick -x` writes the line `(cherry picked from commit …)` in the copy. |
| A commit in the range names a different commit in the range. | This is the same line, but the two copies are in one range. |
| Two commits in the range contain the same change. | `git patch-id` gives the same result for both. |

If two copies are in one range, `shipnotes` marks both.

The line can contain a full hash or a short hash. If a short hash fits more than one commit, `shipnotes` ignores the line.

:::important

Always use `git cherry-pick` with the option `-x`. Without it, the copy on the shipped ref contains no evidence.

:::

## Move the commits to their own group

The mark alone does not change the release notes. To move the commits, write a routing rule with the condition `already_shipped`.

In this example, the fix is also on the branch `release`:

```text title="Example commits"
2852e4f fix: stop crash on empty cart
a6b1b90 feat: add login form
```

The first rule in this config moves the fix and stops:

```yaml title=".shipnotes.yml"
# yaml-language-server: $schema=https://raw.githubusercontent.com/alexander-danilenko/shipnotes/master/schema/shipnotes.schema.json

git:
  shipped_ref: release

groups:
  - name: Features
  - name: Fixes
  - name: Already shipped

routing:
  - already_shipped: true
    actions:
      - add_group: Already shipped
      - break

  - subject: /^feat/i
    actions:
      - add_group: Features

  - subject: /^fix/i
    actions:
      - add_group: Fixes
```

`shipnotes` writes this file:

```markdown title="SHIPNOTES.md"
## Changelog

### Features

- `a6b1b90` feat: add login form by `Jane Smith`

### Already shipped

- `2852e4f` fix: stop crash on empty cart by `Jane Smith`
```

The fix is not under "Fixes", because the action `break` stops the later rules.

## Set the shipped ref

`git.shipped_ref` names the branch or tag that contains your released work. The default is the default branch of your repository.

If your releases ship from a different branch, set this key. If the shipped ref is wrong, `shipnotes` finds no evidence and prints no error.

To make sure that the shipped ref is correct, read the first lines that `shipnotes` prints:

```text title="Terminal"
Reading already-released work from release.
```

## Next step

[Show Jira tickets](jira.md)
