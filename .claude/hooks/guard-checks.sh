#!/bin/sh
# PreToolUse hook: the owner approves every edit that can weaken a check. The list is the `case` below.
#
# When nobody can answer (permission modes bypassPermissions and dontAsk), the edit is denied. settings.json sets
# `onFailure: block`, so a crash of this script also blocks the edit.
#
# Known gap: it sees only the Edit, Write and MultiEdit tools. A shell command or an IDE tool can still change these
# files, because no simple pattern finds such a write without false alarms. The tests, each `#[expect]` in the code and
# the cargo-machete settings in Cargo.toml are free too. Look for all of these in the diff.
set -eu

PATH="${CARGO_HOME:-$HOME/.cargo}/bin:$PATH:/opt/homebrew/bin:/usr/local/bin"

input=$(cat)
file=$(printf '%s' "$input" | jq -r '.tool_input.file_path // empty')

# Find the path inside the repository. The folder may not exist yet, so start at the nearest one that does.
dir=$(dirname "$file")
until [ -d "$dir" ]; do dir=$(dirname "$dir"); done
root=$(git -C "$dir" rev-parse --show-toplevel 2>/dev/null) || exit 0
[ -f "$root/.claude/hooks/guard-checks.sh" ] || exit 0 # Another repository.
path=$(git -C "$dir" rev-parse --show-prefix)${file#"$dir"/}

# Prints the file as it will be after the edit.
edited() {
	printf '%s' "$input" | jq -j --rawfile before "$file" '
		.tool_input
		| if has("content") then .content else
			reduce (.edits // [.])[] as $edit ($before;
				split($edit.old_string) as $parts
				| if ($parts | length) < 2 then .
				elif $edit.replace_all then $parts | join($edit.new_string)
				else $parts[0] + $edit.new_string + ($parts[1:] | join($edit.old_string))
				end)
		end'
}

# Prints the lint settings of the Cargo.toml on stdin, without comments and spaces.
lints() {
	awk '
		{ gsub(/[ \t\r]/, ""); sub(/#[^"\047]*$/, "") } # \047 is a single quote: a # in a string is not a comment.
		/^(#|$)/ { next }
		/^\[/ { in_lints = /^\[(workspace\.)?lints[].]/ }
		in_lints || /^(workspace\.)?lints[.=]/
	'
}

# Prints what decides the result of `just check` in the justfile on stdin: the settings, the variables, and each
# recipe that `check` runs, without comments. Every variable counts, because an exported one such as RUSTFLAGS can turn
# off the lints. Prints nothing when just cannot read it.
checks() {
	copy=$(mktemp)
	cat >"$copy"
	just --justfile "$copy" --dump --dump-format json 2>/dev/null | jq -S '
		def reached($recipes): ., ($recipes[.].dependencies[]?.recipe | reached($recipes));
		def is_comment: length == 1 and (.[0] | type == "string" and test("^\\s*@?#(.*[^\\\\])?$"));
		.recipes as $recipes
		| .settings,
			.assignments,
			(["check", "check-fast" | reached($recipes)] | unique[] | $recipes[.]
				| del(.doc) | .body |= map(select(is_comment | not)))'
	rm -f "$copy"
}

case "$path" in
clippy.toml | */clippy.toml | .clippy.toml | */.clippy.toml | deny.toml | .markdownlint* | */.markdownlint* | \
	rustfmt.toml | */rustfmt.toml | .rustfmt.toml | */.rustfmt.toml)
	what='the lint settings'
	;;
.cargo/* | .config/nextest.toml | rust-toolchain | rust-toolchain.toml) what='how the checks run' ;;
Cargo.toml)
	[ "$(lints <"$file")" != "$(edited | lints)" ] || exit 0
	what='the lint settings'
	;;
justfile)
	after=$(edited | checks)
	[ -z "$after" ] || [ "$(checks <"$file")" != "$after" ] || exit 0
	what='a variable, a setting or a recipe that just check uses, or it breaks the syntax'
	;;
.github/workflows/*) what='a CI workflow' ;;
.claude/hooks/* | .claude/settings.json | .claude/settings.local.json) what='the hooks or the Claude Code settings' ;;
testdata/golden/*)
	[ -e "$file" ] || exit 0
	what='an existing golden file, which is the output contract'
	;;
*) exit 0 ;;
esac

printf '%s' "$input" | jq --arg what "$path: this edit changes $what." '
	(.permission_mode | IN("bypassPermissions", "dontAsk")) as $unattended
	| {hookSpecificOutput: {
		hookEventName: "PreToolUse",
		permissionDecision: (if $unattended then "deny" else "ask" end),
		permissionDecisionReason: ($what + if $unattended
			then " The owner must approve it. Do not work around this: leave the file as it is, and report the change you need and the reason."
			else " Approve it only if it does not weaken a check, or if you want that."
			end)
	}}'
