---
description: All shipnotes commands, options, and exit codes.
---

# Command-line reference

This article lists all commands, options, and exit codes of `shipnotes`.

## Commands

| Command | What it does |
|---|---|
| `shipnotes [<ref>]` | Writes release notes for the commits after `<ref>`. Read [Choose the range](range.md). |
| `shipnotes init <template>` | Writes a config template to `.shipnotes.yml`. Read the [quickstart](quickstart.md). |
| `shipnotes render <file>` | Writes Markdown from a saved JSON file. Read [Render saved data again](render.md). |

The words `init` and `render` must be the first word after `shipnotes`.

### Values for `<ref>`

`<ref>` is a commit hash, `HEAD~N`, a branch, or a tag. The commit at `<ref>` is not in the release notes.

If your branch has the name `render`, write `shipnotes -- render`.

### Values for `<template>`

`conventional`, `jira_simple`, `jira_conventional`, or `example`.

### Values for `<file>`

The path of a JSON file, or `-` to read the data from the previous command.

## Options

| Option | Commands | What it does |
|---|---|---|
| `-o <file>`, `--output <file>` | `shipnotes`, `render` | Writes to this file. With `-`, `shipnotes` prints the result. |
| `--format <format>` | `shipnotes` | `markdown` (default) or `json`. |
| `--template <file>` | `render` | Uses the Markdown template in this file. |
| `--repo-dir <folder>` | All | Uses the repository in this folder. The default is the repository of the current folder. |
| `--workdir <folder>` | `shipnotes` | Keeps only the commits that change a file in this folder. You can repeat it. Read [Select commits by folder](range.md#select-commits-by-folder). |
| `--<config key>=<value>` | `shipnotes`, `render` | Changes the config for one run. Read [Change the config for one run](overrides.md). |
| `-v`, `--version` | | Prints the version. |
| `-h`, `--help` | | Prints the help. |

If a path is relative, it starts in the root folder of the repository.

## Exit codes

| Exit code | Meaning | `shipnotes` wrote the release notes |
|---|---|---|
| `0` | No failure | Yes |
| `1` | An error in the command, in the config, in git, or in Jira | No |
| `2` | The [release gate](ci-gate.md) failed | Yes |

## Next step

[Config reference](config-keys.md)
