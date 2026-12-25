//! The env files, and the `${NAME}` references to environment variables.

use std::path::Path;
use std::{fs, io};

use super::tree::{Node, Problem, Value, join};
use super::{Environment, Error};

#[cfg(test)]
mod tests;

/// The variable that names the home folder.
const HOME: &str = if cfg!(windows) { "USERPROFILE" } else { "HOME" };

/// Returns `environment` with the variables of the env files added. A variable that is already set stays, so a real
/// one wins over every file, and an earlier file over a later one. A file that does not exist is skipped.
///
/// Nothing is written to the process environment, so the `git` command does not see these variables.
pub(super) fn with_files(environment: &Environment, dir: &Path, files: &[String]) -> Result<Environment, Error> {
    let mut all = environment.clone();
    for file in files {
        let path = if let Some(rest) = file.strip_prefix("~/") {
            let home = environment.get(HOME).ok_or_else(|| Error::NoHome {
                path: file.clone(),
                variable: HOME,
            })?;
            Path::new(home).join(rest)
        } else {
            dir.join(file) // An absolute path replaces `dir`.
        };
        let text = match fs::read(&path) {
            // A comment in an old encoding must not make the file useless.
            Ok(bytes) => String::from_utf8_lossy(&bytes).into_owned(),
            Err(reason) if reason.kind() == io::ErrorKind::NotFound => continue,
            Err(reason) => return Err(Error::Read { path, reason }),
        };
        for (name, value) in text.lines().filter_map(parse_line) {
            all.entry(name.to_owned()).or_insert_with(|| value.to_owned());
        }
    }
    Ok(all)
}

/// Reads one line of an env file: `NAME=value`, with an optional `export ` before it and optional quotes around the
/// value. Returns `None` for a blank line, a comment and anything else that sets no variable.
fn parse_line(line: &str) -> Option<(&str, &str)> {
    let line = line.trim();
    if line.starts_with('#') {
        return None;
    }
    let (name, value) = line.strip_prefix("export ").unwrap_or(line).split_once('=')?;
    let (name, value) = (name.trim(), value.trim());
    let unquoted = ['"', '\'']
        .iter()
        .find_map(|quote| value.strip_prefix(*quote)?.strip_suffix(*quote));
    (!name.is_empty()).then_some((name, unquoted.unwrap_or(value)))
}

/// Returns the variable that a value refers to. Only a whole value `$NAME` or `${NAME}` is a reference, so a regex or
/// a query with a `$` in it stays as written.
pub(super) fn reference(value: &str) -> Option<&str> {
    let name = value.strip_prefix('$')?;
    let name = name
        .strip_prefix('{')
        .map_or(Some(name), |inner| inner.strip_suffix('}'))?;
    let is_name = !name.starts_with(|first: char| first.is_ascii_digit())
        && !name.is_empty()
        && name.chars().all(|char| char.is_ascii_alphanumeric() || char == '_');
    is_name.then_some(name)
}

/// Replaces each reference under `node` with the value of its variable, and reports the variables that are not set.
/// `env_files` stays as written, because its files are already read. The decoder reports a reference there.
pub(super) fn expand(node: &mut Node, path: &str, environment: &Environment, problems: &mut Vec<Problem>) {
    match &mut node.value {
        Value::String(text) | Value::Plain(text) => match reference(text).map(|name| (name, environment.get(name))) {
            Some((_, Some(value))) => text.clone_from(value),
            Some((name, None)) => problems.push(Problem {
                source: node.source.clone(),
                key: path.to_owned(),
                message: format!("refers to ${name}, which is not set in the environment or in an env file"),
            }),
            None => {}
        },
        Value::List(_) if path == "env_files" => {}
        Value::List(items) => {
            for (index, item) in items.iter_mut().enumerate() {
                expand(item, &format!("{path}[{index}]"), environment, problems);
            }
        }
        Value::Map(entries) => {
            for (key, entry) in entries {
                expand(entry, &join(path, key), environment, problems);
            }
        }
        Value::Bool(_) | Value::Null | Value::Other => {}
    }
}
