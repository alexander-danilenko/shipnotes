#!/bin/sh
# Stop hook: run `just check-fast` before Claude finishes, when Rust, Cargo or lint files have uncommitted changes.
#
# A failure sends Claude back to work once. It is reported as JSON and not with exit code 2, because Claude Code ignores
# that code when the output contains "No such file".
set -eu

PATH="${CARGO_HOME:-$HOME/.cargo}/bin:$PATH:/opt/homebrew/bin:/usr/local/bin"

input=$(cat)
# Claude already continued because of this hook. Stopping again must work, or the turn never ends.
[ "$(printf '%s' "$input" | jq -r '.stop_hook_active')" != true ] || exit 0

# Claude may work in another worktree than the one the session started in.
cwd=$(printf '%s' "$input" | jq -r '.cwd // "."')
root=$(git -C "$cwd" rev-parse --show-toplevel 2>/dev/null) || root=$CLAUDE_PROJECT_DIR
[ -f "$root/.claude/hooks/check-before-stop.sh" ] || root=$CLAUDE_PROJECT_DIR
cd "$root"

changed=$(git --no-optional-locks status --porcelain --untracked-files=all -- \
	'*.rs' Cargo.toml Cargo.lock '*clippy.toml' '*rustfmt.toml' deny.toml rust-toolchain.toml justfile)
[ -n "$changed" ] || exit 0

output=$(just check-fast 2>&1) || printf '%s\n' "$output" | tail -n 80 | jq -Rs '{
	decision: "block",
	reason: ("`just check-fast` fails. Fix what your change broke. If you did not cause it, tell the user.\n\n" + .)
}'
