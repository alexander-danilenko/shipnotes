//! Checks that the domain does no I/O and does not know the modules that do.
//!
//! Every module is domain unless [`OUTER_MODULES`] names it, so a new or renamed module is checked by default.

use std::path::{Path, PathBuf};
use std::{fs, io};

/// The top-level modules that may do I/O. The domain must not use them.
const OUTER_MODULES: [&str; 5] = ["cli", "config", "git", "jira", "render"];

/// Paths outside this crate that do I/O or need an async runtime.
const IO_PATHS: [&[&str]; 9] = [
    &["std", "env"],
    &["std", "fs"],
    &["std", "io", "stderr"],
    &["std", "io", "stdin"],
    &["std", "io", "stdout"],
    &["std", "net"],
    &["std", "process"],
    &["reqwest"],
    &["tokio"],
];

#[test]
fn the_domain_uses_no_outer_module_and_no_io() -> io::Result<()> {
    let source_dir = Path::new(env!("CARGO_MANIFEST_DIR")).join("src");
    let mut violations = Vec::new();
    for file in rust_files(&source_dir)? {
        let module = module_of(file.strip_prefix(&source_dir).map_err(io::Error::other)?);
        for path in violations_in(&module, &fs::read_to_string(&file)?) {
            violations.push(format!("{} uses {path}", file.display()));
        }
    }
    assert!(
        violations.is_empty(),
        "the domain must not do this:\n{}",
        violations.join("\n")
    );
    Ok(())
}

#[test]
fn every_way_to_write_a_forbidden_path_is_found() {
    let cases = [
        ("use std::fs;", "std::fs"),
        ("use ::std::fs::File;", "std::fs"),
        ("use std::{fmt, fs as files};", "std::fs"),
        (
            "use std::{\n    collections::{BTreeMap, HashMap},\n    process::Command,\n};",
            "std::process",
        ),
        ("fn home() { std::env::var(\"HOME\"); }", "std::env"),
        ("fn ask() { std::io::stdin(); }", "std::io::stdin"),
        ("use std::io::{Error, stdout};", "std::io::stdout"),
        ("#[tokio::test]", "tokio"),
        ("fn get(client: &reqwest::Client) {}", "reqwest"),
        ("use crate::git::Log;", "crate::git"),
        ("use crate::{commit::Commit, jira::Client};", "crate::jira"),
        ("use super::super::config::Config;", "crate::config"),
        ("fn log() -> Vec<crate::cli::Args> {}", "crate::cli"),
    ];
    for (source, expected) in cases {
        assert_eq!(violations_in(&["routing", "rule"], source), [expected], "in {source}");
    }
}

#[test]
fn allowed_code_is_not_reported() {
    let source = "
        //! Not std::fs, and not [`crate::git`].
        use std::{collections::BTreeMap, fmt};
        use crate::{commit::Commit, notes::model::Notes};
        use super::git::Pattern; // routing::git, not crate::git
        fn process(fs: Commit) { fs.git(); }
    ";
    assert_eq!(violations_in(&["routing", "rule"], source), [""; 0]);
}

#[test]
fn outer_modules_and_crate_roots_are_not_checked() {
    for module in ["cli", "config", "git", "jira", "render", "lib", "main"] {
        assert_eq!(violations_in(&[module], "use std::fs;"), [""; 0], "in {module}");
    }
}

#[test]
fn a_module_is_named_after_its_file() {
    for (file, module) in [("commit.rs", vec!["commit"]), ("notes/mod.rs", vec!["notes"])] {
        assert_eq!(module_of(Path::new(file)), module);
    }
    assert_eq!(
        module_of(Path::new("notes/model/ticket.rs")),
        ["notes", "model", "ticket"]
    );
}

/// Lists the Rust files under `dir`.
fn rust_files(dir: &Path) -> io::Result<Vec<PathBuf>> {
    let mut files = Vec::new();
    for entry in fs::read_dir(dir)? {
        let path = entry?.path();
        if path.is_dir() {
            files.extend(rust_files(&path)?);
        } else if path.extension().is_some_and(|extension| extension == "rs") {
            files.push(path);
        }
    }
    Ok(files)
}

/// Returns the module path of a file, given relative to `src`.
fn module_of(file: &Path) -> Vec<&str> {
    file.iter()
        .filter_map(|part| part.to_str())
        .map(|part| part.trim_end_matches(".rs"))
        .filter(|part| *part != "mod")
        .collect()
}

/// Returns the forbidden paths that the `source` of a `module` uses. A module that may do I/O has none.
fn violations_in(module: &[&str], source: &str) -> Vec<String> {
    let top = module.first().copied().unwrap_or_default();
    if OUTER_MODULES.contains(&top) || ["lib", "main"].contains(&top) {
        return Vec::new();
    }
    let mut violations: Vec<String> = paths_in(&spaced(source))
        .iter()
        .filter_map(|path| forbidden(&absolute(module, path)))
        .collect();
    violations.dedup();
    violations
}

/// Returns the start of `path` that makes it forbidden, or `None` when the domain may use it.
fn forbidden(path: &[&str]) -> Option<String> {
    if let ["crate", outer, ..] = path
        && OUTER_MODULES.contains(outer)
    {
        return Some(format!("crate::{outer}"));
    }
    // One word alone is a local name, not a path into a crate.
    IO_PATHS
        .iter()
        .find(|io| path.len() > 1 && path.starts_with(io))
        .map(|io| io.join("::"))
}

/// Resolves the leading `super`s of a `path` that `module` uses, so that it starts with `crate`.
fn absolute<'a>(module: &[&'a str], path: &[&'a str]) -> Vec<&'a str> {
    let supers = path.iter().take_while(|part| **part == "super").count();
    if supers == 0 {
        return path.to_vec();
    }
    let parents = module.iter().take(module.len().saturating_sub(supers));
    ["crate"]
        .iter()
        .chain(parents)
        .chain(path.iter().skip(supers))
        .copied()
        .collect()
}

/// Lists the paths in `tokens`, with every group in braces written out: `std::{fmt, fs}` gives `std::fmt` and
/// `std::fs`.
///
/// shortcut: it reads tokens and not Rust syntax, so it can misread block comments and strings, and it misses a crate
/// that is renamed on import. Use a real parser when that hides or invents a violation.
fn paths_in(tokens: &str) -> Vec<Vec<&str>> {
    let mut paths = Vec::new();
    let mut groups: Vec<Vec<&str>> = Vec::new();
    let mut path: Vec<&str> = Vec::new();
    let mut after_separator = false;
    for token in tokens.split_whitespace() {
        match token {
            "::" => after_separator = true,
            "{" if after_separator => {
                groups.push(path.clone());
                after_separator = false;
            }
            "}" => {
                groups.pop();
            }
            word if word.starts_with(is_name) => {
                if !after_separator {
                    path = groups.last().cloned().unwrap_or_default();
                }
                after_separator = false;
                if word == "use" {
                    path.clear();
                } else {
                    path.push(word);
                    paths.push(path.clone());
                }
            }
            _ => {
                path.clear();
                after_separator = false;
            }
        }
    }
    paths
}

/// Puts spaces around every token of `source`, and drops its line comments.
fn spaced(source: &str) -> String {
    let mut tokens = String::new();
    for character in source
        .lines()
        .flat_map(|line| line.split("//").next().unwrap_or_default().chars().chain(['\n']))
    {
        if is_name(character) || character.is_whitespace() {
            tokens.push(character);
        } else {
            tokens.extend([' ', character, ' ']);
        }
    }
    tokens.replace(" :  : ", " :: ")
}

/// Tells whether `character` can be part of a name.
fn is_name(character: char) -> bool {
    character.is_alphanumeric() || character == '_'
}
