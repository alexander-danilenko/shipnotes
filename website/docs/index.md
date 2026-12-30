---
description: Learn what shipnotes does, what you give it, and what you get back.
---

# What is `shipnotes`?

`shipnotes` is a command-line tool that writes release notes from your git history. You decide which commits go in which section.

## What you give it, and what you get

You give `shipnotes` a git repository. These are the commits since the last release:

```text title="Your commits"
36a4a95 feat: add login form
4959da8 fix: stop crash on empty cart
d2db675 update the logo
```

`shipnotes` writes this file:

```markdown title="SHIPNOTES.md"
## Changelog

### Features

- `36a4a95` feat: add login form by `Jane Smith`

### Fixes

- `4959da8` fix: stop crash on empty cart by `Jane Smith`

### Ungrouped

- `d2db675` update the logo by `Jane Smith`
```

The sections "Features" and "Fixes" come from a config file that you control. No rule matched the third commit, so it is under "Ungrouped". `shipnotes` does not hide it.

## What you can do with it

- **Group commits your way.** Your config defines the sections and the rules. `shipnotes` has no fixed commit types.
- **Add Jira tickets.** If your commits name Jira tickets, `shipnotes` can read the title and the status of each ticket.
- **Control the layout.** You can write your own template for the Markdown file, or get the data as JSON.
- **Stop a bad release.** In a CI pipeline, `shipnotes` can report a failure when your release breaks a rule.

## What you need

- The `shipnotes` program. It is one file, and it installs nothing else.
- The `git` command.
- For Jira only: network access to your Jira site, an account email, and an API token.

## How to read this documentation

Read the pages in the order of the sidebar, from top to bottom. Each page uses only what the pages before it explain.

You can also open one page alone. Each page starts with the terms that it uses.

| Section | What you learn |
|---|---|
| Get started | Install `shipnotes` and write your first release notes. |
| Concepts | What happens in one run, and what each term means. |
| Choose and group commits | Select the commits, and put them in sections. |
| Add Jira | Show tickets, and compare your commits with a planned release. |
| Change the output | Change the format, the links, and the layout. |
| Automate | Change the config for one run, stop a bad release in CI, and use GitHub Actions. |
| Reference | Look up a command, a config key, or a JSON key. |

## Next step

[Install `shipnotes`](install.md)
