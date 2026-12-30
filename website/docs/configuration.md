---
description: Learn where the shipnotes config is, how to write it, and how shipnotes reports config errors.
---

# Configure `shipnotes`

In this article, you learn where the config is, how to write it, and how to correct an error in it.

:::info[Terms in this article]

- **Config**: the settings for `shipnotes`.
- **Config key**: one setting, written with dots. For example, `jira.enabled` is the key `enabled` in the section `jira`.
- **Group**: a section of the release notes, such as "Features".
- **Routing rule**: a rule in the config that puts commits in groups.

:::

## Create the config file

The config is the file `.shipnotes.yml` in the root folder of your repository. Commit it, so that your team shares it.

To create the file, use one of these methods:

- Run `shipnotes init` with the name of a config template. The [quickstart](quickstart.md) shows this method.
- Create an empty file and write only the keys that you need.

### Example: a small config with two groups

This config creates two groups and fills them with two routing rules:

```yaml title=".shipnotes.yml"
# yaml-language-server: $schema=https://raw.githubusercontent.com/alexander-danilenko/shipnotes/master/schema/shipnotes.schema.json

# The order of this list is the order of the sections in the release notes.
groups:
  - name: Fixes      # the first section
  - name: Features   # the second section

# These rules put the commits into the groups.
routing:
  - subject: /^feat/i
    actions:
      - add_group: Features

  - subject: /^fix/i
    actions:
      - add_group: Fixes
```

For example, your repository has these commits, from old to new:

```text title="Example commits"
36a4a95 feat: add login form
4959da8 fix: stop crash on empty cart
4bf51ea Merge branch 'login'
2ae8125 feat!: remove the old API
d2db675 update the logo
```

With this config, `shipnotes` writes this file:

```markdown title="SHIPNOTES.md"
## Changelog

### Fixes

- `4959da8` fix: stop crash on empty cart by `Jane Smith`

### Features

- `36a4a95` feat: add login form by `Jane Smith`
- `2ae8125` feat!: remove the old API by `Jane Smith`

### Ungrouped

- `4bf51ea` Merge branch 'login' by `Jane Smith`
- `d2db675` update the logo by `Jane Smith`
```

:::important

**The order of the list `groups` is important.** "Fixes" is the first section, because it is first in `groups`. The order of the rules in `routing` and the age of the commits do not change the order of the sections.

:::

To show "Features" first, move `- name: Features` to the top of `groups`.

The article [Group commits](routing.md) explains `groups` and `routing` in detail.

### Run without a config file

If there is no config file, `shipnotes` still runs. It then lists every commit, without groups.

## Get help from your editor

In each config example, the first line starts with `# yaml-language-server`. This line connects your editor to a list of all config keys. Editors with a YAML language server then complete keys and mark errors.

`shipnotes init` writes this line for you. If you write the config yourself, copy the line from the example.

:::tip

The word `master` in the address selects the newest list of keys. To match your version of `shipnotes`, replace `master` with its tag, such as `v1.2.0`.

:::

## Keep private settings in a local file

Some settings are only for you, such as an access token. Put them in a second file, `.shipnotes.local.yml`, in the same folder.

1. Create `.shipnotes.local.yml` and write only the keys that are different.
2. Add `.shipnotes.local.yml` to `.gitignore`.

`shipnotes` reads both files. If a key is in both files, the value in the local file wins. A list in the local file replaces the full list in `.shipnotes.yml`.

## Use environment variables in the config

A value can come from an environment variable. Write the name of the variable as the full value:

```yaml title=".shipnotes.yml"
# yaml-language-server: $schema=https://raw.githubusercontent.com/alexander-danilenko/shipnotes/master/schema/shipnotes.schema.json

jira:
  email: ${JIRA_EMAIL}
  token: ${JIRA_API_TOKEN}
```

If a variable is not set, `shipnotes` stops with an error.

### Load variables from a file

By default, `shipnotes` loads variables from the file `.env` in the folder of the config. To load other files, list them in `env_files`:

```yaml title=".shipnotes.yml"
# yaml-language-server: $schema=https://raw.githubusercontent.com/alexander-danilenko/shipnotes/master/schema/shipnotes.schema.json

env_files:
  - .env.local
  - .env
```

- If two files set the same variable, the first file in the list wins.
- A variable that is already in your environment wins over all files.
- `shipnotes` ignores a file that does not exist.

## Correct a config error

`shipnotes` examines the config before it does any other work. If it finds an error, it stops. The message contains the file, the line, and the key.

For example, this rule has a spelling error in the word `subject`:

```yaml title=".shipnotes.yml"
# yaml-language-server: $schema=https://raw.githubusercontent.com/alexander-danilenko/shipnotes/master/schema/shipnotes.schema.json

groups:
  - name: Features

routing:
  - subjct: /^feat/i
    actions:
      - add_group: Features
```

`shipnotes` prints this message and stops:

```text title="Error message"
💥 Configuration validation failed at gate 1 (primary)
  • .shipnotes.yml line 7: routing[0].subjct: unknown key
```

Here, `routing[0]` is the first rule in the list, because `shipnotes` counts from 0. The words "gate 1 (primary)" tell you which file has the error:

| Message | Where the error is |
|---|---|
| `gate 1 (primary)` | In `.shipnotes.yml` |
| `gate 2 (file system)` | In `.shipnotes.local.yml`, or in the two files together |
| `gate 3 (overrides)` | In a value for one run, or in a value that is missing |

## Next step

[Choose the range](range.md)
