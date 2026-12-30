---
description: Copy GitHub Actions workflows that publish release notes and check pull requests with shipnotes.
---

# Use `shipnotes` in GitHub Actions

In this article, you add two workflows to your repository. The first one publishes a release, and the second one checks each pull request.

:::info[Terms in this article]

- **Workflow**: a file that tells GitHub Actions which commands to run, and when.
- **Release tag**: a git tag that marks a release, such as `v1.1.0`.
- **Release gate**: the check that tells your CI pipeline if the release breaks one of your rules.

:::

## Prerequisites

- Your repository is on GitHub.
- Your repository contains the config file `.shipnotes.yml`. To create it, read the [quickstart](quickstart.md).

## Publish a release for each tag

This workflow starts when you push a release tag. It writes the release notes and creates a GitHub release with them.

1. Create this file in your repository:

   ```yaml title=".github/workflows/release-notes.yml"
   name: Release notes
   on:
     push:
       tags: ["v*"]
   permissions:
     contents: write
   jobs:
     release-notes:
       runs-on: ubuntu-latest
       steps:
         - uses: actions/checkout@v7
           with:
             fetch-depth: 0 # the full history and the tags
         - uses: actions/setup-go@v7
           with:
             go-version: stable
         - run: go install github.com/alexander-danilenko/shipnotes@latest
         # From the previous tag to the tag you pushed
         - run: shipnotes "$(git describe --tags --abbrev=0 HEAD^)" -o notes.md
         - run: gh release create "$GITHUB_REF_NAME" --notes-file notes.md
           env:
             GH_TOKEN: ${{ github.token }}
   ```

2. Commit the file and push it.
3. Push a release tag:

   ```bash
   git tag v1.1.0
   git push origin v1.1.0
   ```

The new release is on the **Releases** page of your repository.

:::important

The workflow needs an earlier tag. If your repository has no earlier tag, the workflow stops with an error. Create the first release by hand.

:::

### Why the workflow has these lines

| Line | Reason |
|---|---|
| `fetch-depth: 0` | By default, GitHub Actions downloads only one commit. `shipnotes` needs the full history and the tags. |
| `git describe --tags --abbrev=0 HEAD^` | Finds the tag before the new tag. The release notes start after it. |
| `contents: write` | Permits the workflow to create a release. |

## Check each pull request

This workflow runs `shipnotes` on the commits of a pull request. If the release gate fails, the check fails.

1. Turn on a check in your config. For example, this line does not permit a commit without a group:

   ```yaml title=".shipnotes.yml"
   # yaml-language-server: $schema=https://raw.githubusercontent.com/alexander-danilenko/shipnotes/master/schema/shipnotes.schema.json

   fail_on: [ungrouped]
   ```

2. Create this file in your repository:

   ```yaml title=".github/workflows/check-commits.yml"
   name: Check commits
   on: pull_request
   permissions:
     contents: read
   jobs:
     check-commits:
       runs-on: ubuntu-latest
       steps:
         - uses: actions/checkout@v7
           with:
             fetch-depth: 0 # the full history and the tags
             ref: ${{ github.event.pull_request.head.sha }}
         - uses: actions/setup-go@v7
           with:
             go-version: stable
         - run: go install github.com/alexander-danilenko/shipnotes@latest
         # Only the commits of the pull request
         - run: shipnotes "origin/$GITHUB_BASE_REF" -o -
   ```

The log of the check shows the release notes and the reason for each failure. For all checks, read [Stop a bad release in CI](ci-gate.md).

:::note

The line `ref` selects the last commit of the pull request. Without it, GitHub adds a temporary merge commit, and `shipnotes` reads that commit too.

:::

## Add the Jira account

If your config uses Jira, the workflow needs the email and the token.

1. In your repository on GitHub, open **Settings** > **Secrets and variables** > **Actions**.
2. Add the secrets `JIRA_EMAIL` and `JIRA_API_TOKEN`.
3. In the workflow, add `env` to the step that runs `shipnotes`:

   ```yaml title="One step of the workflow"
   - run: shipnotes "$(git describe --tags --abbrev=0 HEAD^)" -o notes.md
     env:
       JIRA_EMAIL: ${{ secrets.JIRA_EMAIL }}
       JIRA_API_TOKEN: ${{ secrets.JIRA_API_TOKEN }}
   ```

These names must be the same as the names in your config. Read [Show Jira tickets](jira.md).

:::note

GitHub does not give secrets to pull requests from forks. For these pull requests, a check that uses Jira stops with an error.

:::

## Next step

[Command-line reference](cli.md)
