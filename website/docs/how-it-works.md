---
description: Learn the steps of one shipnotes run, from git commits to release notes.
---

# How `shipnotes` works

This article explains what `shipnotes` does in one run. The other articles explain each step in detail.

## The steps of one run

A run has two halves. `shipnotes` first **gathers** the facts, and then it **renders** them as text.

### Gather the facts

1. **Read the config.** `shipnotes` reads `.shipnotes.yml` and makes sure that it has no errors.
2. **Select the commits.** `shipnotes` reads the commits after your last release. These commits are the **range**.
3. **Load the tickets.** This step is only for Jira. `shipnotes` finds the ticket keys in the commit messages and gets the tickets from Jira.
4. **Group the commits.** `shipnotes` compares each commit with your **routing rules**. The rules put commits in **groups**.
5. **Add links.** This step is optional. `shipnotes` changes references in the commit text, such as `(#123)`, into links.

### Render the text

1. **Write the file.** `shipnotes` puts the facts in a **Markdown template** and writes `SHIPNOTES.md`. If you ask for JSON, `shipnotes` writes the facts without a Markdown template.
2. **Check the release gate.** This step is optional. `shipnotes` looks for problems that must stop the release, and prints them.

## One commit, step by step

This example shows how one commit moves through a run:

| Step | What happens to the commit |
|---|---|
| Select | The commit `fix: stop crash on empty cart` is after the tag `v1.0.0`, so it is in the range. |
| Group | The rule "the first line starts with `fix`" matches. The rule puts the commit in the group "Fixes". |
| Render | The Markdown template writes a line for the commit below the heading "Fixes". |

## What `shipnotes` decides, and what you decide

| `shipnotes` decides | You decide |
|---|---|
| Which commits are in the range, from the range start that you give | Where the range starts |
| Which rules match a commit | The groups, the rules, and their order |
| Which commits already shipped, from evidence in git | What to do with those commits |
| Which data the output contains | How the Markdown file looks |

## Two rules that are always true

- **`shipnotes` does not hide a commit.** A commit without a group is under "Ungrouped". Only the action `skip` in your config and the option `--workdir` leave a commit out.
- **`shipnotes` does not guess.** If the config has an error, `shipnotes` stops and tells you the file and the line.

## Next step

[Terms](terms.md)
