//! The config as a tree in which each value knows where it came from.

use std::collections::BTreeMap;
use std::fmt;
use std::path::Path;
use std::sync::Arc;

use serde::de::{DeserializeSeed, Deserializer, Error as _, MapAccess, SeqAccess, Visitor};
use toml::Spanned;
use toml::de::{DeTable, DeValue};

use super::Gate;

#[cfg(test)]
mod tests;

/// Where a config value came from. The order is the order of the layers, then the lines.
#[derive(Debug, Clone, PartialEq, Eq, PartialOrd, Ord)]
pub enum Source {
    /// The default config in the binary.
    Default {
        /// The line in `templates/default.toml`.
        line: usize,
    },
    /// A config file.
    File {
        /// The first gate that reads the file. It puts the main file before the local one.
        gate: Gate,
        /// The path of the file.
        path: Arc<Path>,
        /// The line in the file.
        line: usize,
    },
    /// An environment variable, with its name.
    Variable(String),
    /// A command-line flag, up to the `=`.
    Flag(String),
}

impl fmt::Display for Source {
    fn fmt(&self, formatter: &mut fmt::Formatter<'_>) -> fmt::Result {
        match self {
            Self::Default { line } => write!(formatter, "built-in default (default.toml line {line})"),
            Self::File { path, line, .. } => write!(formatter, "{} line {line}", path.display()),
            Self::Variable(name) => write!(formatter, "variable {name}"),
            Self::Flag(flag) => write!(formatter, "flag {flag}"),
        }
    }
}

/// One thing that is wrong with the config. It never holds the value, which can be a secret.
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct Problem {
    /// Where the value came from. For a missing value, the place that makes it required.
    pub source: Source,
    /// The key, such as `routing[3].subject`. Empty for a syntax error, which has only a line.
    pub key: String,
    /// What is wrong, and what to do.
    pub message: String,
}

impl fmt::Display for Problem {
    fn fmt(&self, formatter: &mut fmt::Formatter<'_>) -> fmt::Result {
        write!(formatter, "{}: ", self.source)?;
        if !self.key.is_empty() {
            write!(formatter, "{}: ", self.key)?;
        }
        formatter.write_str(&self.message)
    }
}

/// A value with its source. Only tests get a `Debug`, because the value can be a secret.
#[derive(Clone)]
#[cfg_attr(test, derive(Debug, PartialEq))]
pub(super) struct Node {
    /// The value.
    pub(super) value: Value,
    /// Where it came from. A table that several layers fill keeps the source of the lowest one.
    pub(super) source: Source,
}

/// The kinds of values that the config uses.
#[derive(Clone)]
#[cfg_attr(test, derive(Debug, PartialEq))]
pub(super) enum Value {
    /// A string.
    String(String),
    /// `true` or `false`.
    Bool(bool),
    /// A list.
    List(Vec<Node>),
    /// A table. TOML gives the order of its keys no meaning, so neither does the config.
    Table(BTreeMap<String, Node>),
    /// A number, a date or a JSON `null`, which no config key takes.
    Other,
}

impl Node {
    /// Parses TOML. `source` makes the source of a value from its line. Returns every syntax error.
    pub(super) fn parse(text: &str, source: impl Fn(usize) -> Source) -> Result<Self, Vec<Problem>> {
        let source_at = |offset| source(text.bytes().take(offset).filter(|byte| *byte == b'\n').count() + 1);
        let (table, errors) = DeTable::parse_recoverable(text);
        if errors.is_empty() {
            return Ok(Self {
                value: Value::from_table(table.into_inner(), &source_at),
                source: source_at(0),
            });
        }
        // The `Display` of the error shows the line of the file, which can hold the token. Its message does not.
        Err(errors
            .iter()
            .map(|error| Problem {
                source: source_at(error.span().unwrap_or_default().start),
                key: String::new(),
                message: format!("not valid TOML: {}", error.message()),
            })
            .collect())
    }

    /// Converts a parsed TOML value.
    fn from_toml(node: Spanned<DeValue<'_>>, source_at: &impl Fn(usize) -> Source) -> Self {
        let source = source_at(node.span().start);
        let value = match node.into_inner() {
            DeValue::String(text) => Value::String(text.into_owned()),
            DeValue::Boolean(value) => Value::Bool(value),
            DeValue::Array(items) => {
                Value::List(items.into_iter().map(|item| Self::from_toml(item, source_at)).collect())
            }
            DeValue::Table(table) => Value::from_table(table, source_at),
            DeValue::Integer(_) | DeValue::Float(_) | DeValue::Datetime(_) => Value::Other,
        };
        Self { value, source }
    }

    /// Parses JSON. Everything in it has the same source. The error is a data error only when an object repeats a key.
    pub(super) fn from_json(text: &str, source: &Source) -> serde_json::Result<Self> {
        let mut deserializer = serde_json::Deserializer::from_str(text);
        let node = Json(source).deserialize(&mut deserializer)?;
        deserializer.end()?;
        Ok(node)
    }

    /// Lays `over` on top. Tables merge key by key, so an empty table changes nothing. Any other value replaces the
    /// one below it whole: a joined list would leave no way to remove or reorder an item.
    pub(super) fn merge(&mut self, over: Self) {
        match (&mut self.value, over) {
            (
                Value::Table(entries),
                Self {
                    value: Value::Table(over),
                    ..
                },
            ) => {
                for (key, node) in over {
                    match entries.get_mut(&key) {
                        Some(entry) => entry.merge(node),
                        None => {
                            entries.insert(key, node);
                        }
                    }
                }
            }
            (_, over) => *self = over,
        }
    }

    /// Returns the value of a dotted key such as `jira.filter.jql`.
    pub(super) fn at(&self, key: &str) -> Option<&Self> {
        key.split('.').try_fold(self, |node, name| node.get(name))
    }

    /// Returns the value of `name` when this is a table that has it.
    pub(super) fn get(&self, name: &str) -> Option<&Self> {
        match &self.value {
            Value::Table(entries) => entries.get(name),
            _ => None,
        }
    }

    /// Puts this value in one table for each part of a dotted key, ready to merge.
    pub(super) fn nested_under(self, key: &str) -> Self {
        key.rsplit('.').fold(self, |node, name| Self {
            source: node.source.clone(),
            value: Value::Table(BTreeMap::from([(name.to_owned(), node)])),
        })
    }
}

/// Reads JSON into a [`Node`] in which everything has this source. It exists because `serde_json::Value` keeps the last
/// of two equal keys in silence, and then a rule would lose a condition.
struct Json<'s>(&'s Source);

impl<'de> DeserializeSeed<'de> for Json<'_> {
    type Value = Node;

    fn deserialize<D: Deserializer<'de>>(self, deserializer: D) -> Result<Node, D::Error> {
        let value = deserializer.deserialize_any(Self(self.0))?;
        Ok(Node {
            value,
            source: self.0.clone(),
        })
    }
}

impl<'de> Visitor<'de> for Json<'_> {
    type Value = Value;

    fn expecting(&self, formatter: &mut fmt::Formatter<'_>) -> fmt::Result {
        formatter.write_str("a JSON value")
    }

    fn visit_str<E>(self, text: &str) -> Result<Value, E> {
        Ok(Value::String(text.to_owned()))
    }

    fn visit_bool<E>(self, value: bool) -> Result<Value, E> {
        Ok(Value::Bool(value))
    }

    fn visit_i64<E>(self, _: i64) -> Result<Value, E> {
        Ok(Value::Other)
    }

    fn visit_u64<E>(self, _: u64) -> Result<Value, E> {
        Ok(Value::Other)
    }

    fn visit_f64<E>(self, _: f64) -> Result<Value, E> {
        Ok(Value::Other)
    }

    fn visit_unit<E>(self) -> Result<Value, E> {
        Ok(Value::Other)
    }

    fn visit_seq<A: SeqAccess<'de>>(self, mut items: A) -> Result<Value, A::Error> {
        let mut nodes = Vec::new();
        while let Some(node) = items.next_element_seed(Self(self.0))? {
            nodes.push(node);
        }
        Ok(Value::List(nodes))
    }

    fn visit_map<A: MapAccess<'de>>(self, mut entries: A) -> Result<Value, A::Error> {
        let mut nodes = BTreeMap::new();
        while let Some(key) = entries.next_key::<String>()? {
            if nodes.contains_key(&key) {
                return Err(A::Error::custom(format_args!("duplicate key `{key}`")));
            }
            nodes.insert(key, entries.next_value_seed(Self(self.0))?);
        }
        Ok(Value::Table(nodes))
    }
}

impl Value {
    /// Converts a parsed TOML table.
    fn from_table(table: DeTable<'_>, source_at: &impl Fn(usize) -> Source) -> Self {
        let entries = table.into_iter();
        Self::Table(
            entries
                .map(|(key, value)| (key.into_inner().into_owned(), Node::from_toml(value, source_at)))
                .collect(),
        )
    }
}

/// Joins a key to the path of the table that holds it.
pub(super) fn join(path: &str, key: &str) -> String {
    if path.is_empty() {
        key.to_owned()
    } else {
        format!("{path}.{key}")
    }
}
