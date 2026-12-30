---
description: Replace a config value for one run with an option or an environment variable.
---

# Change the config for one run

In this article, you change a config value for one run. The config file stays the same.

:::info[Terms in this article]

- **Config key**: one setting, written with dots, such as `jira.enabled`.
- **Override**: a value that replaces a config key for one run.
- **Routing rule**: a rule in the config that puts commits in groups.

:::

## Two ways to write an override

You can change every config key in two ways. These two commands do the same thing:

| Way | Example |
|---|---|
| Option | `shipnotes --github.repo=acme/widgets` |
| Environment variable | `SHIPNOTES_GITHUB_REPO=acme/widgets shipnotes` |

- **Option:** write `--`, the config key, `=`, and the value. The `=` is always necessary.
- **Environment variable:** write `SHIPNOTES_` and the config key in uppercase letters. Replace each dot with `_`.

If the value contains spaces, put it in quotation marks:

```bash
shipnotes --jira.filter.jql="fixVersion = 1.2.0"
```

## Change a list

Some keys contain a list, such as `routing` and `fail_on`. Write the value as a JSON list, and select what to do with it:

| Goal | Option | End of the variable name |
|---|---|---|
| Replace the list | `--routing=[…]` | `SHIPNOTES_ROUTING` |
| Add to the end of the list | `--routing+=[…]` | `SHIPNOTES_ROUTING__APPEND` |
| Add to the start of the list | `--routing^=[…]` | `SHIPNOTES_ROUTING__PREPEND` |

For example, this command adds a rule before all other rules. The rule leaves out commits that start with `chore`:

```bash
shipnotes --routing^='[{"subject":"/^chore/i","actions":["skip"]}]'
```

An override can add full rules. It cannot change a part of a rule.

## Which value wins

A key can have a value in more than one place. The place with the highest number wins:

1. The default value of `shipnotes`
2. `.shipnotes.yml`
3. `.shipnotes.local.yml`
4. An environment variable that starts with `SHIPNOTES_`
5. An option in the command

## Next step

[Stop a bad release in CI](ci-gate.md)
