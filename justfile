# The checks. `just check` is the one command for people, Claude Code and CI.
#
# Tools: rustup, just, cargo-nextest, cargo-llvm-cov, cargo-deny, cargo-machete and, for `just mutants`, cargo-mutants.
# `just archive` also needs cargo-zigbuild and zig, and macOS for the two macOS targets.

# The lowest accepted share of covered lines, in percent. It can only go up.
coverage_floor := "92"

# rustup's cargo obeys rust-toolchain.toml. A cargo from Homebrew or a Linux package does not, so rustup goes first.
export PATH := env("CARGO_HOME", home_directory() / ".cargo") / "bin:" + env("PATH")

# List the recipes.
default:
    @just --list

# Run every check. CI runs each recipe named here as its own job.
check: check-fast coverage doc-test doc deny machete hooks

# Run the checks that need no test run.
check-fast: fmt long-lines clippy

# Fail when a file is not formatted. `cargo fmt` fixes it.
fmt:
    cargo fmt --check

# Fail on a line over 120 characters that rustfmt leaves alone, such as a comment.
long-lines:
    @# git grep exits with 1 when nothing matches, and with more than 1 when it cannot search.
    @LC_ALL=C.UTF-8 git grep --untracked --line-number --extended-regexp '.{121}' -- '*.rs'; \
        test $? -eq 1 || { echo 'error: lines over 120 characters, or the search failed' >&2; exit 1; }

# Fail on any lint, in the code and in the tests.
clippy:
    cargo clippy --locked --all-targets -- -D warnings

# Run every test except the doc tests, and fail when too few lines are covered.
coverage:
    cargo llvm-cov nextest --locked --fail-under-lines {{ coverage_floor }}

# Run the examples in the docs.
doc-test:
    cargo test --locked --doc

# Build the docs, private items included, and fail on a broken link.
doc:
    @# Plain `cargo doc` skips the binary, because the library has the same name. For the same reason, Cargo warns about
    @# an output filename collision (rust-lang/cargo#6313). The library docs come last, so they are the ones you read.
    RUSTDOCFLAGS='-D warnings' cargo doc --locked --no-deps --document-private-items --bins
    RUSTDOCFLAGS='-D warnings' cargo doc --locked --no-deps --document-private-items

# Fail on a dependency with a known vulnerability, or a license or source that is not allowed.
deny:
    cargo deny --locked check

# Fail on an unused dependency.
machete:
    cargo machete

# Test the Claude Code hooks. This needs jq.
hooks:
    .claude/hooks/test.sh

# Fail when a bug planted in a line changed since `base` passes the tests. Run `git add` on new files first.
mutants base="origin/master":
    mkdir -p target
    @# The options undo user settings that change the diff into one cargo-mutants cannot read.
    git diff --default-prefix --no-ext-diff --no-color --merge-base {{ quote(base) }} -- '*.rs' > target/mutants.diff
    cargo mutants --in-diff target/mutants.diff --test-tool nextest --jobs 4

# Run `just mutants` before each `git push`, on the lines that the push changes.
install-git-hooks:
    git config core.hooksPath .githooks

# Build dist/shipnotes-<version>-<system>-<processor>.zip for one Rust target.
[script("bash", "-euo", "pipefail")]
archive target:
    build=zigbuild exe=''
    case {{ quote(target) }} in
        *-linux-musl) system=linux ;;
        *-apple-darwin) system=macos build=build ;;
        *-pc-windows-gnu*) system=windows exe=.exe ;;
        *) echo 'error: {{ target }} is not a release target' >&2; exit 1 ;;
    esac
    case {{ quote(target) }} in x86_64-*) processor=x86_64 ;; *) processor=arm64 ;; esac
    # The oldest supported macOS. Without it, the build machine decides.
    export MACOSX_DEPLOYMENT_TARGET=13.0
    # Without it, the panic messages of the dependencies hold the home path of the build machine.
    export RUSTFLAGS="--remap-path-prefix=$HOME="
    rustup target add {{ quote(target) }}
    cargo "$build" --release --locked --target {{ quote(target) }}
    binary=target/{{ target }}/release/shipnotes$exe
    if grep -qF "$HOME" "$binary"; then
        echo 'error: the binary contains the home path of this machine' >&2; exit 1
    fi
    # A new compiler can change the default of the musl targets to dynamic linking.
    if [ "$system" = linux ] && ! file "$binary" | grep -q 'static'; then
        echo 'error: the Linux binary is not static' >&2; exit 1
    fi
    version=$(cargo pkgid --locked | sed 's/.*[#@]//')
    archive=dist/shipnotes-$version-$system-$processor.zip
    mkdir -p dist
    rm -f "$archive" # zip would add to an old one.
    zip -qjX "$archive" "$binary" README.md LICENSE

# Build all six release archives into dist/, and publish nothing. It is slow, so `check` leaves it out.
snapshot: (archive "x86_64-unknown-linux-musl") (archive "aarch64-unknown-linux-musl") (archive "x86_64-apple-darwin") (archive "aarch64-apple-darwin") (archive "x86_64-pc-windows-gnu") (archive "aarch64-pc-windows-gnullvm")

# It needs macOS, and a login of `gh` and of `cargo`. Until the last two commands, nothing is public.
#
# Build and publish the release of the version in Cargo.toml, on GitHub and then on crates.io.
[script("bash", "-euo", "pipefail")]
release:
    fail() { echo "error: $1" >&2; exit 1; }
    version=$(cargo pkgid --locked | sed 's/.*[#@]//')
    tag=v$version
    commit=$(git rev-parse HEAD)
    case $version in *-dev) fail "$version is a development version, so set the version of the release first" ;; esac
    git fetch --quiet --tags origin master
    [ "$commit" = "$(git rev-parse FETCH_HEAD)" ] || fail 'HEAD is not the newest commit of master on GitHub'
    [ -z "$(git status --porcelain)" ] || fail 'there are changes that are not committed'
    # Git ignores a local config, but it would change the release notes.
    for config in .shipnotes.local.yml .shipnotes.local.yaml; do
        [ ! -e "$config" ] || fail "move $config away during the release"
    done
    [ -z "$(git ls-remote origin "refs/tags/$tag")" ] || fail "the tag $tag is already on GitHub"
    cargo owner --list shipnotes >/dev/null || fail 'cargo has no token for crates.io'

    just check
    cargo publish --dry-run --locked
    just snapshot

    # The range starts at the last full release: a pre-release such as v2.0.0-rc1 has a hyphen.
    previous_tag=$(git describe --tags --abbrev=0 --match 'v*' --exclude '*-*' HEAD^)
    work=$(mktemp -d)
    trap 'rm -rf "$work"' EXIT
    unzip -q "dist/shipnotes-$version-macos-$(uname -m).zip" shipnotes -d "$work"
    "$work/shipnotes" "$previous_tag" -o "$work/notes.md"
    (cd dist && shasum -a 256 "shipnotes-$version"-*.zip > checksums.txt)
    options=(--target "$commit" --title "$tag" --notes-file "$work/notes.md")
    case $version in *-*) options+=(--prerelease) ;; esac
    # `gh` uploads to a draft and then publishes it, which creates the tag. So the tag never comes without the archives.
    gh release create "$tag" "${options[@]}" -- "dist/shipnotes-$version"-*.zip dist/checksums.txt
    # crates.io comes last, because a version there can never be deleted. The dry run above has built the package.
    cargo publish --locked --no-verify
