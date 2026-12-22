#!/bin/sh
# Tests the hooks: each one gets sample input as Claude Code sends it, in a small repository. Run it with `just hooks`.
set -eu

project=$(git rev-parse --show-toplevel)
# When git starts this script (`git rebase --exec`), GIT_DIR points at the real repository, not at the sample one.
# shellcheck disable=SC2046 # One word for each variable.
unset $(git rev-parse --local-env-vars)
hooks=$project/.claude/hooks
mkdir -p "$project/target"
# Inside target/, so that rustup finds rust-toolchain.toml.
repo=$(mktemp -d "$project/target/hooks.XXXXXX")
trap 'rm -rf "$repo"' EXIT

cd "$repo"
git init -q
mkdir -p .claude/hooks src testdata/golden
cp "$hooks"/*.sh .claude/hooks/
cp "$project/Cargo.toml" "$project/rustfmt.toml" "$project/justfile" .
echo old >testdata/golden/old.golden
git add .
git -c user.name=test -c user.email=test@example.com -c commit.gpgsign=false commit -qm test
export CLAUDE_PROJECT_DIR="$repo"

failed=0
# expect <name> <expected> <actual>
expect() {
	[ "$2" = "$3" ] || {
		printf 'FAILED: %s\n  expected: %s\n  actual:   %s\n' "$1" "$2" "$3" >&2
		failed=1
	}
}

# --- format-rust.sh ---

# format <file>: prints the exit code of the hook after an edit of the file.
format() {
	code=0
	jq -n --arg file "$repo/$1" '{tool_input: {file_path: $file}}' | "$hooks/format-rust.sh" 2>/dev/null || code=$?
	echo "$code"
}

# `gen` is a keyword only in edition 2024, and `missing` is a module that does not exist yet.
printf 'mod missing;\nfn  main( ){ r#gen( ) }' >src/main.rs
expect 'a Rust file is formatted' 0 "$(format src/main.rs)"
expect 'the format is that of rustfmt' "$(printf 'mod missing;\nfn main() {\n    r#gen()\n}\n.')" "$(cat src/main.rs; echo .)"
echo 'fn main( {' >src/main.rs
expect 'a syntax error is reported' 2 "$(format src/main.rs)"
expect 'a file with a syntax error is kept' 'fn main( {' "$(cat src/main.rs)"
expect 'another file is ignored' 0 "$(format testdata/golden/old.golden)"
rm src/main.rs

# --- check-before-stop.sh ---

# stop <stop_hook_active>: prints the decision of the hook, or nothing when Claude may stop.
stop() {
	jq -n --arg cwd "$repo/src" --argjson active "$1" '{cwd: $cwd, stop_hook_active: $active}' |
		"$hooks/check-before-stop.sh" | jq -r '.decision + " " + (.reason | contains("No such file: broken") | tostring)'
}

printf 'check-fast:\n    @echo "No such file: broken"; test ! -e src/bad.rs\n' >justfile
git -c user.name=test -c user.email=test@example.com -c commit.gpgsign=false commit -qam 'stub check-fast'
mkdir -p src
echo note >note.txt
expect 'no Rust change: nothing runs' '' "$(stop false)"
echo >src/good.rs
expect 'the check passes: Claude may stop' '' "$(stop false)"
echo >src/bad.rs
expect 'the check fails: Claude continues and sees why' 'block true' "$(stop false)"
expect 'the hook never blocks twice in a row' '' "$(stop true)"
rm src/*.rs
echo '# changed' >>Cargo.toml
echo >src/bad.rs
git add src/bad.rs
git -c user.name=test -c user.email=test@example.com -c commit.gpgsign=false commit -qm 'add bad.rs' -- src/bad.rs
expect 'a changed Cargo.toml runs the check' 'block true' "$(stop false)"
cp "$project/Cargo.toml" "$project/justfile" .

# --- guard-checks.sh ---

# guard <mode> <file> <tool input fields>: prints the decision of the hook, or `free`.
guard() {
	jq -n --arg mode "$1" --arg file "$repo/$2" --argjson fields "$3" \
		'{permission_mode: $mode, tool_input: ({file_path: $file} + $fields)}' |
		"$hooks/guard-checks.sh" | jq -rs '.[0].hookSpecificOutput.permissionDecision // "free"'
}

# edit <old> <new>: prints the fields of an Edit call.
edit() {
	jq -n --arg old "$1" --arg new "$2" '{old_string: $old, new_string: $new}'
}

for file in clippy.toml src/.rustfmt.toml deny.toml .markdownlint-cli2.yaml .github/workflows/new.yml \
	.cargo/config.toml .config/nextest.toml rust-toolchain.toml \
	.claude/settings.json .claude/hooks/guard-checks.sh testdata/golden/old.golden; do
	expect "$file is guarded" ask "$(guard default "$file" '{"content": ""}')"
	expect "$file is denied when nobody can answer" deny "$(guard bypassPermissions "$file" '{"content": ""}')"
done
expect 'dontAsk is denied too' deny "$(guard dontAsk clippy.toml '{"content": ""}')"
for file in src/main.rs new/folder/file.rs testdata/golden/new.golden docs/clippy.md; do
	expect "$file is free" free "$(guard default "$file" '{"content": ""}')"
done

# judge <expected> <file> <old text> <new text> <name>: checks the decision for an edit of text that is in the file.
judge() {
	grep -qF -- "$3" "$2" || expect "$5: the sample text is in $2" yes no
	expect "$5" "$1" "$(guard default "$2" "$(edit "$3" "$4")")"
}
judge ask Cargo.toml 'unwrap_used = "warn"' 'unwrap_used = "allow"' 'a loosened lint'
judge ask Cargo.toml '[lints.clippy]' '[package.metadata]' 'a renamed lint table'
judge free Cargo.toml '# Runtime code' '# All code' 'a comment between the lints'
judge free Cargo.toml 'todo = "warn"' 'todo = "warn" # note' 'a comment after a lint'
judge ask Cargo.toml 'todo = "warn"' 'todo = "allow" # was "warn"' 'a loosened lint with a comment'
judge free Cargo.toml '[lints.clippy]' '[lints.clippy] # note' 'a comment after a lint table'
judge free Cargo.toml '[lints.rust]' "$(printf '[dependencies]\nserde = "1"\n\n[lints.rust]')" 'a new dependency'
judge ask justfile 'coverage_floor := "92"' 'coverage_floor := "10"' 'a lower coverage floor'
judge ask justfile ' -- -D warnings' '' 'a weaker recipe of check-fast'
judge ask justfile 'doc-test doc deny' 'doc-test doc' 'a recipe removed from check'
judge ask justfile 'default:' "$(printf 'set shell := ["true"]\n\ndefault:')" 'a shell that runs nothing'
judge ask justfile 'default:' "$(printf 'export RUSTFLAGS := "--cap-lints=allow"\n\ndefault:')" 'a variable that turns off the lints'
judge ask justfile 'default:' 'default' 'a syntax error'
judge free justfile 'default:' "$(printf 'run:\n    cargo run\n\ndefault:')" 'a new recipe'
judge free justfile 'mkdir -p target' 'mkdir -p target/x' 'a recipe that check does not run'
judge free justfile '# Fail on any lint' '# Report any lint' 'a comment on a check'
judge free justfile '@# git grep exits' '@# It exits' 'a comment in a check'
expect 'Write with the same lints is free' free \
	"$(guard default Cargo.toml "$(jq -n --rawfile text Cargo.toml '{content: ($text + "\n[dependencies]\n")}')")"
expect 'Write without the lints is guarded' ask "$(guard default Cargo.toml '{"content": "[package]\n"}')"
expect 'MultiEdit is judged as a whole' ask "$(guard default Cargo.toml \
	'{"edits": [{"old_string": "MIT", "new_string": "ISC"}, {"old_string": "\"warn\"", "new_string": "\"allow\"", "replace_all": true}]}')"

[ "$failed" = 0 ] && echo 'hooks: all tests passed'
