//! The config as a tree in which each value knows where it came from.

use std::collections::BTreeMap;
use std::collections::btree_map::Entry;
use std::fmt;
use std::path::Path;
use std::sync::Arc;

use saphyr_parser::{Event, Parser, ScalarStyle, StrInput, Tag};
use serde::de::{DeserializeSeed, Deserializer, Error as _, MapAccess, SeqAccess, Visitor};

use super::Gate;

#[cfg(test)]
mod tests;

/// How deep lists and maps can nest in a YAML file. `serde_json` has the same limit for the JSON of a flag. Each level
/// uses the stack, and a stack that is full ends the program without a message.
const MAX_DEPTH: usize = 128;

/// How much the aliases of a YAML file can copy, in bytes of text and one more for each value. Aliases of aliases grow
/// without limit, so a file of ten lines could use all the memory.
const MAX_COPIED: usize = 100_000;

/// Where a config value came from. The order is the order of the layers, then the lines.
#[derive(Debug, Clone, PartialEq, Eq, PartialOrd, Ord)]
pub enum Source {
    /// The default config in the binary.
    Default {
        /// The line in `templates/default.yml`.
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
            Self::Default { line } => write!(formatter, "built-in default (default.yml line {line})"),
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
    /// The key, such as `routing[3].subject`. Empty for a syntax error, which has only a line, and for the whole file.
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
    /// Where it came from. A map that several layers fill keeps the source of the lowest one.
    pub(super) source: Source,
}

/// The kinds of values that the config uses.
#[derive(Clone)]
#[cfg_attr(test, derive(Debug, PartialEq))]
pub(super) enum Value {
    /// A text that is never anything else: in quotes or in a block in YAML, or from JSON or an override.
    String(String),
    /// A text without quotes in YAML, such as `Fixes`, `12` or `true`. The key decides how to read it, so a number or a
    /// date is a string where the config wants a string.
    Plain(String),
    /// `true` or `false`, from JSON or an override.
    Bool(bool),
    /// A list.
    List(Vec<Node>),
    /// A map. The order of its keys has no meaning.
    Map(BTreeMap<String, Node>),
    /// `null`, or nothing at all after the key. It counts as not set.
    Null,
    /// Binary data, or a number or a `null` in JSON, which no config key takes.
    Other,
}

impl Node {
    /// Parses YAML. `source` makes the source of a value from its line. Adds each repeated key to `problems` and goes
    /// on, so that the decoder can report the other problems too. Fails at the first error after
    /// which there is no tree to go on with, such as a syntax error.
    pub(super) fn parse(
        text: &str,
        source: impl Fn(usize) -> Source,
        problems: &mut Vec<Problem>,
    ) -> Result<Self, Problem> {
        let mut yaml = Yaml {
            parser: Parser::new_from_str(text),
            source,
            anchors: BTreeMap::new(),
            copies_left: MAX_COPIED,
            problems,
        };
        yaml.document()
    }

    /// Returns the text of a string.
    pub(super) fn text(&self) -> Option<&str> {
        match &self.value {
            Value::String(text) | Value::Plain(text) => Some(text),
            _ => None,
        }
    }

    /// Returns the value of a Bool. YAML 1.1 also has `yes`, `no`, `on` and `off`, and people still write them.
    pub(super) fn boolean(&self) -> Option<bool> {
        match &self.value {
            Value::Bool(value) => Some(*value),
            Value::Plain(text) => match text.to_ascii_lowercase().as_str() {
                "true" | "yes" | "on" | "y" => Some(true),
                "false" | "no" | "off" | "n" => Some(false),
                _ => None,
            },
            _ => None,
        }
    }

    /// Takes the size of this value from `copies_left`. Returns whether it is small enough, and at most `depth` deep.
    fn fits(&self, depth: usize, copies_left: &mut usize) -> bool {
        let mut take = |size| {
            let left = copies_left.checked_sub(size);
            *copies_left = left.unwrap_or_default();
            left.is_some()
        };
        let Some(depth) = depth.checked_sub(1) else {
            return false;
        };
        match &self.value {
            Value::String(text) | Value::Plain(text) => take(text.len() + 1),
            Value::Bool(_) | Value::Null | Value::Other => take(1),
            Value::List(items) => take(1) && items.iter().all(|item| item.fits(depth, copies_left)),
            Value::Map(entries) => {
                take(1 + entries.keys().map(String::len).sum::<usize>())
                    && entries.values().all(|entry| entry.fits(depth, copies_left))
            }
        }
    }

    /// Parses JSON. Everything in it has the same source. The error is a data error only when an object repeats a key.
    pub(super) fn from_json(text: &str, source: &Source) -> serde_json::Result<Self> {
        let mut deserializer = serde_json::Deserializer::from_str(text);
        let node = Json(source).deserialize(&mut deserializer)?;
        deserializer.end()?;
        Ok(node)
    }

    /// Lays `over` on top. Maps merge key by key, so an empty map changes nothing. Neither does a `null` over a map: it
    /// is a section with every key in a comment. Any other value replaces the one below it whole: a joined list would
    /// leave no way to remove or reorder an item.
    pub(super) fn merge(&mut self, over: Self) {
        match (&mut self.value, over) {
            (
                Value::Map(entries),
                Self {
                    value: Value::Map(over),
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
            (Value::Map(_), Self { value: Value::Null, .. }) => {}
            (_, over) => *self = over,
        }
    }

    /// Returns the value of a dotted key such as `jira.filter.jql`.
    pub(super) fn at(&self, key: &str) -> Option<&Self> {
        key.split('.').try_fold(self, |node, name| node.get(name))
    }

    /// Returns the value of `name` when this is a map that has it.
    pub(super) fn get(&self, name: &str) -> Option<&Self> {
        match &self.value {
            Value::Map(entries) => entries.get(name),
            _ => None,
        }
    }

    /// Puts this value in one map for each part of a dotted key, ready to merge.
    pub(super) fn nested_under(self, key: &str) -> Self {
        key.rsplit('.').fold(self, |node, name| Self {
            source: node.source.clone(),
            value: Value::Map(BTreeMap::from([(name.to_owned(), node)])),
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
        Ok(Value::Map(nodes))
    }
}

/// Reads the events of the YAML parser into a [`Node`].
struct Yaml<'t, S> {
    /// Where the events come from.
    parser: Parser<'t, StrInput<'t>>,
    /// Makes the source of a value from its line.
    source: S,
    /// The values with an anchor so far, by the number that the parser gives the anchor.
    anchors: BTreeMap<usize, Node>,
    /// How much the aliases can still copy.
    copies_left: usize,
    /// The repeated keys.
    problems: &'t mut Vec<Problem>,
}

impl<'t, S: Fn(usize) -> Source> Yaml<'t, S> {
    /// Reads the whole file, which is one document.
    fn document(&mut self) -> Result<Node, Problem> {
        self.next()?; // The start of the file.
        let (Event::DocumentStart(_), _) = self.next()? else {
            // Nothing, or only comments.
            return Ok(Node {
                value: Value::Null,
                source: (self.source)(1),
            });
        };
        let root = self.next()?;
        let root = self.node(root, "", MAX_DEPTH)?;
        self.next()?; // The end of the document.
        match self.next()? {
            (Event::DocumentStart(_), line) => Err(self.problem(
                line,
                "",
                "a second YAML document starts here, but the config is one document. Remove the line `---` or `...` \
                between them",
            )),
            _ => Ok(root),
        }
    }

    /// Returns the next event and its line.
    fn next(&mut self) -> Result<(Event<'t>, usize), Problem> {
        match self.parser.next_event() {
            Some(Ok((event, span))) => Ok((event, span.start.line())),
            // The messages of the parser have no text of the file, which can be the token. One of them names a
            // character, but only a `%`, `@` or `` ` `` that needs quotes.
            Some(Err(error)) => Err(self.problem(
                error.marker().line(),
                "",
                &format!(
                    "not valid YAML: {}. Check the indentation, and put a regex or a text with special characters in \
                    single quotes",
                    error.info()
                ),
            )),
            None => Ok((Event::StreamEnd, 1)),
        }
    }

    /// Reads the value that starts with this event. `path` is its key.
    fn node(&mut self, (event, line): (Event<'t>, usize), path: &str, depth: usize) -> Result<Node, Problem> {
        let Some(inner) = depth.checked_sub(1) else {
            return Err(self.problem(line, "", "too many lists and maps inside each other"));
        };
        let (value, anchor) = match event {
            Event::Alias(anchor) => return self.copy(anchor, line, path, depth),
            Event::SequenceStart(anchor, _) => (self.list(path, inner)?, anchor),
            Event::MappingStart(anchor, _) => (self.map(path, inner)?, anchor),
            Event::Scalar(text, style, anchor, tag) => {
                (Value::scalar(text.into_owned(), style, tag.as_deref()), anchor)
            }
            _ => (Value::Null, 0),
        };
        let node = Node {
            value,
            source: (self.source)(line),
        };
        self.remember(anchor, &node);
        Ok(node)
    }

    /// Reads the items of a list, up to its end.
    fn list(&mut self, path: &str, depth: usize) -> Result<Value, Problem> {
        let mut items = Vec::new();
        loop {
            match self.next()? {
                (Event::SequenceEnd, _) => return Ok(Value::List(items)),
                event => items.push(self.node(event, &format!("{path}[{}]", items.len()), depth)?),
            }
        }
    }

    /// Reads the entries of a map, up to its end. A repeated key is a problem, because one of its values would be lost.
    fn map(&mut self, path: &str, depth: usize) -> Result<Value, Problem> {
        let mut entries = BTreeMap::new();
        loop {
            let (key, line) = match self.next()? {
                (Event::MappingEnd, _) => return Ok(Value::Map(entries)),
                (Event::Scalar(text, _, anchor, _), line) => {
                    let key = Node {
                        value: Value::String(text.to_string()),
                        source: (self.source)(line),
                    };
                    self.remember(anchor, &key);
                    (text.into_owned(), line)
                }
                (_, line) => {
                    return Err(self.problem(line, path, "a key must be a text, not a list, a map or an alias"));
                }
            };
            let path = join(path, &key);
            let value = self.next()?;
            // The value of a section starts on the line after its key, and the user looks for the key.
            let node = Node {
                source: (self.source)(line),
                ..self.node(value, &path, depth)?
            };
            match entries.entry(key) {
                Entry::Vacant(entry) => {
                    entry.insert(node);
                }
                Entry::Occupied(first) => {
                    let first = &first.get().source;
                    let message = format!(
                        "already set at {first}. Keep one of them. In a rule, `or` joins conditions of one kind"
                    );
                    self.problems.push(self.problem(line, &path, &message));
                }
            }
        }
    }

    /// Keeps the value of an anchor. The parser gives the number 0 to a value without one.
    fn remember(&mut self, anchor: usize, node: &Node) {
        if anchor != 0 {
            self.anchors.insert(anchor, node.clone());
        }
    }

    /// Returns a copy of the value that an alias names. The values inside keep the lines where they are written.
    fn copy(&mut self, anchor: usize, line: usize, path: &str, depth: usize) -> Result<Node, Problem> {
        let Some(node) = self.anchors.get(&anchor) else {
            return Err(self.problem(line, path, "the alias is inside the value that it names"));
        };
        if !node.fits(depth, &mut self.copies_left) {
            let message = "the aliases of this file copy too much. Write the value here without an alias";
            return Err(self.problem(line, path, message));
        }
        Ok(Node {
            value: node.value.clone(),
            source: (self.source)(line),
        })
    }

    /// Makes a problem at a line of the file.
    fn problem(&self, line: usize, key: &str, message: &str) -> Problem {
        Problem {
            source: (self.source)(line),
            key: key.to_owned(),
            message: message.to_owned(),
        }
    }
}

impl Value {
    /// Types a YAML scalar. An explicit tag such as `!!str` wins over the quotes. A tag of another program means
    /// nothing here.
    fn scalar(text: String, style: ScalarStyle, tag: Option<&Tag>) -> Self {
        let kind = tag
            .filter(|tag| tag.is_yaml_core_schema())
            .map(|tag| tag.suffix.as_str());
        let is_plain = kind.map_or(style == ScalarStyle::Plain, |kind| kind != "str");
        match text.as_str() {
            _ if kind == Some("binary") => Self::Other,
            _ if !is_plain => Self::String(text),
            "" | "~" | "null" | "Null" | "NULL" => Self::Null,
            _ => Self::Plain(text),
        }
    }
}

/// Joins a key to the path of the map that holds it.
pub(super) fn join(path: &str, key: &str) -> String {
    if path.is_empty() {
        key.to_owned()
    } else {
        format!("{path}.{key}")
    }
}
