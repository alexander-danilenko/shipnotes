---
description: Choose between Markdown and JSON, and choose where shipnotes writes the result.
---

# Choose the output format

In this article, you choose the format of the release notes and where `shipnotes` writes them.

:::info[Terms in this article]

- **Release notes**: the file that `shipnotes` writes.
- **Markdown template**: a text with placeholders that sets the layout of the Markdown file.

:::

## Choose Markdown or JSON

| Format | Use it to | Command | Default file |
|---|---|---|---|
| Markdown | Publish the release notes for people. | `shipnotes` | `SHIPNOTES.md` |
| JSON | Give the data to a different program. | `shipnotes --format=json` | `SHIPNOTES.json` |

Both formats contain the result of the same run. The JSON file contains all data. The Markdown file contains the data that the Markdown template shows.

## Write to a different file

Use the option `-o`:

```bash
shipnotes -o docs/CHANGES.md
```

If the path is relative, it starts in the root folder of the repository.

## Send the release notes to a different program

If you write `-` as the file name, `shipnotes` prints the release notes and writes no file. You can then send them to a different program.

On macOS, this command copies the release notes to the clipboard:

```bash
shipnotes -o - | pbcopy
```

This command shows the names of the groups with the program `jq`:

```bash
shipnotes --format=json -o - | jq .groups_order
```

:::note

`shipnotes` prints its progress, warnings, and errors to a separate stream (stderr). They do not go to the other program.

:::

## Next step

[Add links](links.md)
