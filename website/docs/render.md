---
description: Write Markdown release notes from a saved JSON file, without git and Jira.
---

# Render saved data again

In this article, you write Markdown release notes from a JSON file that `shipnotes` wrote before.

:::info[Terms in this article]

- **Gather**: the first half of a run. `shipnotes` reads git and Jira, and groups the commits.
- **Render**: the second half of a run. `shipnotes` changes the gathered facts into text.
- **Markdown template**: a text with placeholders that sets the layout of the Markdown file.

:::

## When to use it

The command `shipnotes render` does only the second half of a run. It does not read git, and it does not connect to Jira. Use it to do one of these things:

- Write two versions of the release notes from the same data, for two groups of readers.
- Correct the data by hand before you publish it.
- [Test a Markdown template](test-template.md).

## Write two versions from the same data

1. Gather the data one time:

   ```bash
   shipnotes --format=json
   ```

2. Render the version from your config:

   ```bash
   shipnotes render SHIPNOTES.json -o SHIPNOTES.md
   ```

3. Render the second version with a different template:

   ```bash
   shipnotes render SHIPNOTES.json --template qa.tmpl -o QA.md
   ```

## Change the data before you render it

This command gathers the data, changes it with the program `jq`, and renders the result. The first `-` after `render` tells `shipnotes` to read the data from the previous command:

```bash
shipnotes --format=json -o - | jq 'del(.missing_tickets[])' | shipnotes render - -o SHIPNOTES.md
```

The example removes the list of missing tickets, so the section "Missing tickets" is not in the file.

## Which template `shipnotes` uses

`shipnotes` uses the first template that it finds:

1. The file in the option `--template`.
2. The key `markdown.template` in your config.
3. The built-in template.

## Rules for the JSON file

- The file can contain only the keys that `shipnotes` knows. If it contains a different key, `shipnotes` stops with an error.
- If a different major version of `shipnotes` wrote the file, `shipnotes` stops with an error.

:::note

`shipnotes render` reads your config. If Jira is on in the config, the Jira email and token must be set, although `shipnotes` does not connect to Jira.

:::

## Next step

[Change the config for one run](overrides.md)
