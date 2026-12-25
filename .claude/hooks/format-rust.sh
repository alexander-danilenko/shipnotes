#!/bin/sh
# PostToolUse hook: format a Rust file after Claude edits it, as `cargo fmt` does.
#
# rustfmt reads the file from stdin, because with a path it also formats the modules the file declares, and fails when
# one of them does not exist yet. Exit code 2 shows a syntax error to Claude.
set -eu

# rustup's rustfmt obeys rust-toolchain.toml. One from Homebrew does not, so rustup goes first.
PATH="${CARGO_HOME:-$HOME/.cargo}/bin:$PATH:/opt/homebrew/bin:/usr/local/bin"

file=$(jq -r '.tool_input.file_path // empty')
case "$file" in
*.rs) ;;
*) exit 0 ;;
esac

# rustfmt finds rustfmt.toml and the toolchain from the current folder, but only Cargo.toml knows the edition.
cd "$(dirname "$file")"
root=$(git rev-parse --show-toplevel 2>/dev/null) || exit 0
[ -f "$root/Cargo.toml" ] || exit 0
edition=$(sed -n 's/^edition = "\(.*\)"$/\1/p' "$root/Cargo.toml")

formatted=$(mktemp)
trap 'rm -f "$formatted"' EXIT
rustfmt --edition "$edition" <"$file" >"$formatted" || {
	echo "rustfmt could not format $file (<stdin> above). Fix the problem it reports." >&2
	exit 2
}
cmp -s "$formatted" "$file" || cat "$formatted" >"$file"
