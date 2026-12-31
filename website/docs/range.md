---
description: Select which commits go in the release notes.
---

# Choose the range

In this article, you select the commits that go in the release notes.

:::info[Terms in this article]

- **Ref**: a name that git accepts for a commit, such as a hash, a branch, or a tag.
- **Range**: the commits that one set of release notes describes.
- **Range start**: the ref that the range starts after.

:::

## Understand the range

The range starts **after** the range start and ends at `HEAD`, your current commit. The commit at the range start is not in the release notes.

For example, the range start is the tag `v1.0.0`:

| Commit | In the range? |
|---|---|
| `feat: first version` (tag `v1.0.0`) | No. This is the range start. |
| `feat: add login form` | Yes |
| `fix: stop crash on empty cart` (`HEAD`) | Yes |

## Give the range start in the command

Write the ref after `shipnotes`:

| Goal | Command |
|---|---|
| All commits after a tag | `shipnotes v1.0.0` |
| The last 10 commits on a branch without merges | `shipnotes HEAD~10` |
| The commits of your current branch, after it left `main` | `shipnotes $(git merge-base origin/main HEAD)` |

## Let `shipnotes` find the range start

You can also run `shipnotes` without a ref. `shipnotes` then uses the first range start that it finds:

1. The config key `git.last_ref`, if you set it.
2. The newest version tag on your git remote that your current commit contains.

If `shipnotes` finds no range start, it stops with an error.

:::important

For the second method, the tag must be on the remote. If the tag is only on your computer, push it first or write it in the command.

:::

`shipnotes` does not ask for a password when it reads the tags. If the remote needs credentials that git does not have, `shipnotes` stops with an error. Save the credentials in git or `ssh-agent`, or write the ref in the command.

## Set the range start in the config

To always start at the same ref, set `git.last_ref`:

```yaml title=".shipnotes.yml"
# yaml-language-server: $schema=https://raw.githubusercontent.com/alexander-danilenko/shipnotes/master/schema/shipnotes.schema.json

git:
  last_ref: v1.0.0
```

A ref in the command wins over this key.

If your repository has more than one remote, set `git.remote` to the name of the remote with the release tags. The default is the first remote.

## Select commits by folder

One repository can contain more than one project. To write release notes for one project, select its folder with `--workdir`. `shipnotes` then keeps only the commits that change a file in this folder.

For example, these are the commits after the tag `v1.0.0`:

| Commit | Changed file |
|---|---|
| `feat: add login form` | `backend/login.go` |
| `fix: stop crash on empty cart` | `frontend/cart.js` |
| `docs: describe the login form` | `docs/backend/login.md` |
| `chore: update the logo` | `frontend/logo.svg` |

The backend has two folders, so repeat the option. A commit stays if it changes a file in one or more of the folders:

```bash title="Terminal"
shipnotes v1.0.0 --workdir ./backend --workdir ./docs/backend
```

`shipnotes` prints how many commits it filtered out:

```text title="Terminal"
Commits: 4 in the range, 2 filtered out (no change in the selected folders), 2 for the release notes
```

Without a config, it writes this file:

```markdown title="SHIPNOTES.md"
## Changelog

- `34c05cb` feat: add login form by `Jane Smith`
- `407f4d1` docs: describe the login form by `Jane Smith`
```

:::important

Always write the ref in the command. The newest tag can belong to a different project in the repository, and `shipnotes` does not know this.

:::

These rules apply to the folder:

- It is a plain folder, not a pattern. The character `*` has no special meaning.
- A relative path starts in the root folder of the repository.
- The folder must be in the repository. If it is not, `shipnotes` stops with an error.
- A merge commit stays if the merge changes a file in the folder.

This option needs git 2.31 or newer.

If you use Jira, also [limit your Jira query to the project](jira.md#use-jira-with---workdir).

## Next step

[Group commits](routing.md)
