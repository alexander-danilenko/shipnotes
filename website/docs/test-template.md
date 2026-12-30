---
description: Test a Markdown template on your own data, on your computer or in the browser.
---

# Test a Markdown template

In this article, you test a Markdown template on your own release data. You do not need to read git or Jira again for each test.

:::info[Terms in this article]

- **Markdown template**: a text with placeholders that sets the layout of the Markdown file.
- **Gather**: the first half of a run. `shipnotes` reads git and Jira, and groups the commits.
- **Render**: the second half of a run. `shipnotes` changes the gathered facts into text.

:::

## Method 1: Test on your computer

This method gives the same result as a real run.

1. Gather the data one time. `shipnotes` writes the file `SHIPNOTES.json`:

   ```bash
   shipnotes --format=json
   ```

2. Write your template in a file. This example uses the file `my-template.tmpl` in the root folder of the repository.
3. Render the data with your template. `shipnotes` prints the result:

   ```bash
   shipnotes render SHIPNOTES.json --template my-template.tmpl -o -
   ```

4. Change the template, and do step 3 again until the result is correct.
5. Copy the template to the key `markdown.template` in your config.

## Method 2: Test in the browser

The [minijinja playground](https://mitsuhiko.github.io/minijinja/) shows the result while you type.

:::caution

Do not share the address of the playground page. The address contains your template and your release data.

:::

1. Run `shipnotes --format=json`.
2. Copy the content of `SHIPNOTES.json` to the tab **Context**.
3. Double-click the name `index.html` and change it to `notes.md`. With the old name, the playground changes characters such as `&` and `<`.
4. Copy your template to the editor. Remove the indentation that it has in the config.
5. In the settings, set **Undefined behavior** to **Strict** and turn on **Keep trailing newline**.

The playground has some filters that `shipnotes` does not have. For this reason, use method 1 for the last test.

## Next step

[Render saved data again](render.md)
