//! Values for config keys from environment variables and flags.

use super::Environment;
use super::model::Secret;
use super::schema::{Kind, keys};
use super::tree::{Node, Problem, Source, Value};

#[cfg(test)]
mod tests;

/// How an override changes the value of its key.
#[derive(Debug, Clone, Copy, PartialEq, Eq)]
enum Op {
    /// `=` sets the value.
    Replace,
    /// `+=` adds items to the end of a list.
    Append,
    /// `^=` adds items to the start of a list.
    Prepend,
}

/// One value for a config key from outside the config files.
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct Override {
    /// The dotted key, such as `jira.filter.jql`.
    key: String,
    /// How to change the value.
    op: Op,
    /// The text as given. The type of the key decides how to read it.
    value: Secret,
    /// The variable or the flag.
    source: Source,
}

impl Override {
    /// Reads an argument such as `--jira.filter.jql=project = A` or `--routing+=[...]`.
    ///
    /// Returns `None` for any other argument, such as `--format=json`. A dotted name that is no config key is still an
    /// override, so that the user hears about the wrong key and not about an unknown flag.
    #[must_use]
    pub fn from_flag(argument: &str) -> Option<Self> {
        let (name, value) = argument.strip_prefix("--")?.split_once('=')?;
        let (key, op, sign) = if let Some(key) = name.strip_suffix('+') {
            (key, Op::Append, "+=")
        } else if let Some(key) = name.strip_suffix('^') {
            (key, Op::Prepend, "^=")
        } else {
            (name, Op::Replace, "=")
        };
        (key.contains('.') || keys().contains_key(key)).then(|| Self {
            key: key.to_owned(),
            op,
            value: Secret::new(value),
            source: Source::Flag(format!("--{key}{sign}")),
        })
    }
}

/// Returns the overrides that the environment sets. An empty variable counts as set. A `SHIPNOTES_*` variable that
/// matches no key is ignored, because other tools can use the same environment.
pub(super) fn from_environment(environment: &Environment) -> Vec<Override> {
    let forms = [("", Op::Replace), ("__PREPEND", Op::Prepend), ("__APPEND", Op::Append)];
    let read = |key: &str, (suffix, op): (&str, Op)| {
        let name = variable(key) + suffix;
        environment.get(&name).map(|value| Override {
            key: key.to_owned(),
            op,
            value: Secret::new(value),
            source: Source::Variable(name),
        })
    };
    keys()
        .keys()
        .flat_map(|key| forms.iter().filter_map(|form| read(key, *form)))
        .collect()
}

/// Returns the variable that overrides a key: `SHIPNOTES_JIRA_FILTER_JQL` for `jira.filter.jql`.
fn variable(key: &str) -> String {
    format!("SHIPNOTES_{}", key.replace('.', "_").to_uppercase())
}

/// Applies the overrides to `tree` in order, so a later one wins. Returns the problems of those that do not apply.
pub(super) fn apply<'a>(tree: &mut Node, overrides: impl Iterator<Item = &'a Override>) -> Vec<Problem> {
    let mut problems = Vec::new();
    let keys = keys();
    for item in overrides {
        match value(tree, item, keys.get(&item.key).copied()) {
            Ok(value) => tree.merge(
                Node {
                    value,
                    source: item.source.clone(),
                }
                .nested_under(&item.key),
            ),
            Err(message) => problems.push(Problem {
                source: item.source.clone(),
                key: item.key.clone(),
                message,
            }),
        }
    }
    problems
}

/// Reads the text of an override by the type of its key. `Append` and `Prepend` add to the list in `tree`.
fn value(tree: &Node, item: &Override, kind: Option<Kind>) -> Result<Value, String> {
    let Override { key, op, value, source } = item;
    let text = value.expose();
    match (kind, op) {
        (None, _) => Err("unknown key".to_owned()),
        (Some(Kind::List), op) => {
            let items = match Node::from_json(text, source).map(|node| node.value) {
                Ok(Value::List(items)) => items,
                Err(error) if error.is_data() => return Err(error.to_string()),
                _ => return Err(r#"must be a JSON array, such as ["a", "b"]"#.to_owned()),
            };
            let current = match tree.at(key).map(|node| &node.value) {
                Some(Value::List(current)) => current.as_slice(),
                _ => &[],
            };
            Ok(Value::List(match op {
                Op::Replace => items,
                Op::Append => [current, &items].concat(),
                Op::Prepend => [&items, current].concat(),
            }))
        }
        (Some(_), Op::Append | Op::Prepend) => Err("is not a list, so only = can set it".to_owned()),
        (Some(Kind::String), Op::Replace) => Ok(Value::String(text.to_owned())),
        (Some(Kind::Bool), Op::Replace) => match text.to_ascii_lowercase().as_str() {
            "true" => Ok(Value::Bool(true)),
            // CI systems pass a setting that is not set as an empty variable.
            "false" | "" => Ok(Value::Bool(false)),
            _ => Err("must be true or false".to_owned()),
        },
    }
}
