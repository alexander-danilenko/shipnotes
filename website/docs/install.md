---
description: Install the shipnotes program on Linux, macOS, or Windows.
---

# Install `shipnotes`

In this article, you install the `shipnotes` program and make sure that it runs. Use one of the two methods.

## Prerequisites

- The `git` command.

## Method 1: Download the program

1. Open the [latest release](https://github.com/alexander-danilenko/shipnotes/releases/latest).
2. Download the archive for your system. There are archives for Linux, macOS, and Windows, for amd64 and arm64.
3. Extract the archive.
4. Move `shipnotes` to a folder that is in your `PATH`.

:::tip

To make sure that the download is complete, compare it with the `checksums.txt` file of the release.

:::

## Method 2: Install with Go

If you have [Go](https://go.dev/dl/) 1.27 or newer, run this command:

```bash
go install github.com/alexander-danilenko/shipnotes@latest
```

## Make sure that it runs

Run this command:

```bash
shipnotes --version
```

`shipnotes` prints its version.

## Next step

[Quickstart: Write your first release notes](quickstart.md)
