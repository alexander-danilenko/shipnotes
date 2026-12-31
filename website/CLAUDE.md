# Documentation website: writing rules

This folder is the documentation website of `shipnotes`, a [Docusaurus](https://docusaurus.io/) site. The pages are the Markdown files in `docs/`. These rules apply to every page there.

## The reader

Write for a tired reader with ADHD who is not a native English speaker and does not know `shipnotes`. The reader opens pages in one of two ways, and both must work:

- **From top to bottom.** The sidebar is the reading order. Reading every page in that order is enough to understand the whole tool. A page uses only what the pages above it explain.
- **One random page.** The page explains its own terms and its own examples, so the reader cannot misunderstand it.

## Language: Simplified Technical English, strict

Use the `/cortex-communication:simple-english` skill in **strict** mode for every page. When it disagrees with the Microsoft style below, it wins. The most important rules:

- A sentence has at most 20 words in an instruction and 25 words in an explanation. One instruction per sentence.
- Use simple tenses and the active voice. Use only the modals can, will and must.
- Put the condition before the command: "If the tag is not on the remote, push it."
- Do not use contractions, semicolons, em dashes, "e.g." or "i.e.".
- Never change code, commands, config keys or error messages to follow these rules.

## Terms: one word, one meaning

`docs/terms.md` is the list of terms for users, and [`CONCEPTS.md`](../CONCEPTS.md) is the full vocabulary of the project. Use their words and no synonyms.

- A page that uses terms starts with a `:::info[Terms in this article]` box. It repeats the short meaning of each term that the reader needs for that page.
- A new term goes in `docs/terms.md` in the same change, with the same meaning as in `CONCEPTS.md`.
- Always write "config template" (what `shipnotes init` writes) or "Markdown template" (the layout). Never write only "template" where both are possible.
- Write "release gate" for the CI check. Do not use "gate" for the check of the config.
- Write "group" for what `shipnotes` does with commits, never "sort". "Sort" means to put things in an order, and `shipnotes` does not change the order of commits.
- Always write `shipnotes` in backticks, also in headings and links, because it is a command. The only exception is the `description` in the frontmatter, which is plain text.
- Write "subject" for the first line of a commit message, and "ticket" for a Jira issue.

## Structure: Microsoft Learn style

Follow the [Microsoft Writing Style Guide](https://learn.microsoft.com/en-us/style-guide/welcome/) and the structure of Microsoft Learn articles.

### Give each page one type

| Type | Its job | Title |
|---|---|---|
| Overview | Says what something is and why to use it | A question: "What is `shipnotes`?" |
| Quickstart | Gets one result fast | "Quickstart: " and a verb |
| Concept | Explains how something works | A noun, or "How … works" |
| How-to | Completes one task | A verb: "Add links" |
| Reference | Lists all commands, keys or values | A noun: "Config reference" |

### Order the parts of a page

1. The `description` in the frontmatter: one sentence.
2. The title (H1).
3. One or two sentences that say what the reader does or learns: "In this article, you …".
4. The terms box.
5. "Prerequisites", only if the reader needs something first.
6. The content, with the most common task first.
7. "Next step", with one link to the next page in the sidebar. The last page has none.

### Write headings and text

- Use sentence case. Start the heading of a task with a verb. A heading must make sense without the headings above it.
- Speak to the reader as "you".
- Keep a paragraph to three sentences or fewer. Use a numbered list for steps, a bullet list for facts, and a table to compare.
- Use `:::note`, `:::tip`, `:::important` and `:::caution` only for facts that the reader must not miss.

## Examples

A reader who only looks at the code blocks must still understand the page.

- **Put the result directly after its cause.** The block after a config or a Markdown template is the result of that same config or template. Never show the output of something else there. If other text comes between, name the config in the sentence before the result.
- **Show the input too.** An example that has a result also shows its commits.
- **Give every block a `title`:** `Example commits`, `.shipnotes.yml`, `SHIPNOTES.md`, `Terminal`.
- **Use the same example repository on every page:** the commits after `v1.0.0` in `docs/routing.md`, and `PROJ-1`, `PROJ-2`, `PROJ-3` and `PROJ-9` for Jira.
- **Label a number that names an item:** write "Rule №3", not "3", because a number alone looks like a count. Use the same label in the config comment and in the text.
- **Use real output.** Run `shipnotes` and copy what it writes. Never write a result by hand.
- **Start every `.shipnotes.yml` block with the schema line** (`# yaml-language-server: $schema=...`, the `master` address) and an empty line, so the reader can paste it as a new config.

`docs/template-examples.md` shows every Markdown template that `shipnotes` has, with its result for one JSON input. `internal/cli/website_examples_test.go` renders each one, and fails when a template or a result on the page is out of date. Correct the page by hand.

## Change the pages

- Add each new page to `sidebars.js`, at the place where its reader already knows everything it uses. Then correct the "Next step" links of the pages before and after it, and restart `npm start`: a running preview shows a false link error for a new page.
- The release workflow is in `docs/github-actions.md` and on the home page (`src/pages/index.js`). Change both together.
- A new config key also goes in `docs/config-keys.md`, a new option in `docs/cli.md`, and a new JSON key in `docs/json-output.md`.
- Use the Node version in `.nvmrc` (`nvm use`). `package.json` overrides packages that have vulnerabilities, and `stubs/` holds two small replacements. When you update Docusaurus, remove each override that it no longer needs.
- Link to a page with a relative `.md` path, so the link also works on GitHub. Link to a file outside `docs/` with its full GitHub address.

## Check your work

```bash
npm ci && npm start          # preview while you edit, in this folder
npm run build                # must pass: it fails on a broken link or anchor
npx markdownlint-cli2        # from the repository root: must report 0 issues
go test ./internal/cli       # from the repository root: the template examples
```
