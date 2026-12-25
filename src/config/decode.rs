//! Reads the merged tree into the typed [`Config`], and checks it on the way.
//!
//! A problem does not stop the decoder: it notes the problem at the source of the value and goes on, so that the user
//! can fix everything in one pass.

use std::collections::BTreeMap;

use regex::Regex;
use serde::Deserialize;
use serde::de::IntoDeserializer as _;
use serde::de::value::Error as NameError;
use url::Url;

use super::environment::reference;
use super::model::{Config, FailCheck, Filter, Git, Github, Group, Jira, JiraField, Markdown, Preprocessor, Project};
use super::tree::{Node, Problem, Value, join};
use super::{Error, Gate, Secret};
use crate::render::markdown::check as check_template;
use crate::routing::parse_regex;

mod routing;
#[cfg(test)]
mod tests;

/// Decodes and checks `tree`. Fails when there is any problem, or when there are `earlier` ones.
pub(super) fn decode(tree: &Node, gate: Gate, earlier: Vec<Problem>) -> Result<Config, Error> {
    let mut decoder = Decoder {
        is_last: gate == Gate::Overrides,
        is_jira_off: false,
        problems: earlier,
    };
    let root = Item {
        key: String::new(),
        node: tree,
    };
    let config = decoder.map(root, Decoder::config).unwrap_or_default();
    if decoder.problems.is_empty() {
        Ok(config)
    } else {
        Err(Error::invalid(gate, decoder.problems))
    }
}

/// Collects the problems of one tree.
struct Decoder {
    /// Whether this is the last gate, which requires values.
    is_last: bool,
    /// Whether this is the last gate and Jira is off, so that everything that needs Jira is a problem.
    is_jira_off: bool,
    /// The problems so far.
    problems: Vec<Problem>,
}

/// A value with its full key.
struct Item<'t> {
    /// The key, such as `routing[3].subject`.
    key: String,
    /// The value.
    node: &'t Node,
}

/// A map while the decoder reads it.
struct Map<'t> {
    /// The map itself.
    item: Item<'t>,
    /// The entries that nothing has read yet. What is left at the end is unknown.
    rest: BTreeMap<&'t str, &'t Node>,
}

impl<'t> Map<'t> {
    /// Takes the value of `key` out, or returns `None` when it is not set. A `null` is not set either.
    fn take(&mut self, key: &str) -> Option<Item<'t>> {
        let node = self.rest.remove(key)?;
        (!matches!(node.value, Value::Null)).then(|| Item {
            key: join(&self.item.key, key),
            node,
        })
    }

    /// Tells whether `key` has no value. A `null`, an empty string and an empty list clear a value of a lower layer.
    fn is_unset(&self, key: &str) -> bool {
        self.item.node.get(key).is_none_or(|node| match &node.value {
            Value::String(text) | Value::Plain(text) => text.is_empty(),
            Value::List(items) => items.iter().all(|item| matches!(item.value, Value::Null)),
            Value::Null => true,
            _ => false,
        })
    }

    /// Returns `key` for a problem with a value that can be missing. Then the source is that of `reason`, the key that
    /// makes it required, or else that of the map.
    fn locate(&self, key: &str, reason: Option<&str>) -> Item<'t> {
        let node = self.item.node;
        Item {
            key: join(&self.item.key, key),
            node: node.get(key).or_else(|| node.get(reason?)).unwrap_or(node),
        }
    }
}

impl Decoder {
    /// Reads the whole config.
    fn config(&mut self, root: &mut Map<'_>) -> Config {
        // Jira comes first, because the other keys can need it.
        let jira = self.section(root, "jira", Self::jira);
        self.is_jira_off = self.is_last && !jira.enabled;
        let has_filter = jira.filter.jql.is_some();
        let mut rule_names = BTreeMap::new();
        Config {
            env_files: self.list(root, "env_files", |decoder, item| {
                let path = decoder.string(&item)?;
                if reference(path).is_some() {
                    let message = "must be a path. A reference does not work here, because these files are read first";
                    decoder.report(&item, message);
                }
                Some(path.to_owned())
            }),
            groups: self.list(root, "groups", |decoder, item| decoder.map(item, Self::group).flatten()),
            routing: self.list(root, "routing", |decoder, item| decoder.rule(item, &mut rule_names)),
            preprocessors: self.list(root, "preprocessors", |decoder, item| decoder.preprocessor(&item)),
            fail_on: self.list(root, "fail_on", |decoder, item| decoder.fail_check(&item, has_filter)),
            git: self.section(root, "git", |decoder, git| Git {
                remote: decoder.text(git, "remote"),
                last_ref: decoder.text(git, "last_ref"),
                shipped_ref: decoder.text(git, "shipped_ref"),
            }),
            github: self.section(root, "github", |decoder, github| Github {
                repo: decoder.text(github, "repo"),
            }),
            markdown: self.section(root, "markdown", |decoder, markdown| {
                let item = markdown.locate("template", None);
                if markdown.is_unset("template") {
                    let message = "must not be empty. Remove the key to use the built-in template";
                    decoder.report(&item, message);
                }
                let template = decoder.text(markdown, "template").unwrap_or_default();
                if let Err(error) = check_template(&template) {
                    decoder.report(&item, error.to_string());
                }
                Markdown { template }
            }),
            jira,
        }
    }

    /// Reads the `jira` section.
    fn jira(&mut self, map: &mut Map<'_>) -> Jira {
        let jira = Jira {
            enabled: map.take("enabled").and_then(|item| self.boolean(&item)) == Some(true),
            base_url: self.text(map, "base_url"),
            email: self.text(map, "email"),
            token: self.text(map, "token").map(Secret::new),
            commit_subject_regex: self.optional_regex(map, "commit_subject_regex"),
            commit_body_regex: self.optional_regex(map, "commit_body_regex"),
            projects: self.list(map, "projects", |decoder, item| {
                let (key, name) = decoder.pair(&item, "must be a map with one entry: `KEY: Name`")?;
                Some(Project { key, name })
            }),
            fields: self.list(map, "fields", |decoder, item| {
                let (alias, field) = decoder.pair(&item, "must be a map with one entry: `alias: field`")?;
                let source = item.node.source.clone();
                Some(JiraField { alias, field, source })
            }),
            filter: self.section(map, "filter", |decoder, filter| Filter {
                // A blank query is no query.
                jql: decoder.text(filter, "jql").filter(|jql| !jql.trim().is_empty()),
            }),
        };
        if self.is_last && jira.enabled {
            let mut require = |key, is_valid: bool, message| {
                if !is_valid {
                    self.report(&map.locate(key, Some("enabled")), message);
                }
            };
            require(
                "base_url",
                jira.base_url.as_deref().is_some_and(is_web_url),
                "must be an http or https URL, such as https://acme.atlassian.net, when jira.enabled is true",
            );
            require(
                "email",
                jira.email.as_deref().is_some_and(is_email),
                "must be one email address when jira.enabled is true",
            );
            for key in ["token", "commit_subject_regex"] {
                require(key, !map.is_unset(key), "is required when jira.enabled is true");
            }
        }
        jira
    }

    /// Reads one group.
    fn group(&mut self, map: &mut Map<'_>) -> Option<Group> {
        if map.is_unset("name") {
            self.report(&map.locate("name", None), "is required: a group needs a name");
        }
        let description = self.text(map, "description");
        let name = self.text(map, "name")?;
        Some(Group { name, description })
    }

    /// Reads one preprocessor.
    fn preprocessor(&mut self, item: &Item<'_>) -> Option<Preprocessor> {
        let preprocessor = self.name(item)?;
        if self.is_jira_off && preprocessor == Preprocessor::JiraMarkdownLinks {
            self.report(
                item,
                "needs Jira. Set jira.enabled to true, or remove this preprocessor",
            );
        }
        Some(preprocessor)
    }

    /// Reads one check of the release gate. Only the Jira filter can tell which tickets are missing.
    fn fail_check(&mut self, item: &Item<'_>, has_filter: bool) -> Option<FailCheck> {
        let check = self.name(item)?;
        if check == FailCheck::MissingTickets && self.is_jira_off {
            self.report(item, "needs Jira. Set jira.enabled to true, or remove this check");
        } else if check == FailCheck::MissingTickets && self.is_last && !has_filter {
            self.report(
                item,
                "needs jira.filter.jql, the query that names the tickets of the release",
            );
        }
        Some(check)
    }

    /// Notes a problem with `item`.
    fn report(&mut self, item: &Item<'_>, message: impl Into<String>) {
        self.problems.push(Problem {
            source: item.node.source.clone(),
            key: item.key.clone(),
            message: message.into(),
        });
    }

    /// Reads a map, and reports the keys that `read` did not take.
    fn map<'t, T>(&mut self, item: Item<'t>, read: impl FnOnce(&mut Self, &mut Map<'t>) -> T) -> Option<T> {
        let Value::Map(entries) = &item.node.value else {
            self.report(&item, "must be a map");
            return None;
        };
        let rest = entries.iter().map(|(key, node)| (key.as_str(), node)).collect();
        let mut map = Map { item, rest };
        let value = read(self, &mut map);
        while let Some((key, node)) = map.rest.pop_first() {
            let key = join(&map.item.key, key);
            self.report(&Item { key, node }, "unknown key");
        }
        Some(value)
    }

    /// Reads the map under `key`. A missing one has no values.
    fn section<'t, T: Default>(
        &mut self,
        parent: &mut Map<'t>,
        key: &str,
        read: impl FnOnce(&mut Self, &mut Map<'t>) -> T,
    ) -> T {
        let item = parent.take(key);
        item.and_then(|item| self.map(item, read)).unwrap_or_default()
    }

    /// Reads the list under `key`. A missing one is empty. An item without a value is skipped, because it is a `-` with
    /// the rest of its line in a comment. `read` returns `None` for an item that it reported.
    fn list<'t, T>(
        &mut self,
        map: &mut Map<'t>,
        key: &str,
        mut read: impl FnMut(&mut Self, Item<'t>) -> Option<T>,
    ) -> Vec<T> {
        let Some(item) = map.take(key) else {
            return Vec::new();
        };
        let Some(items) = self.items(&item, "must be a list") else {
            return Vec::new();
        };
        items
            .into_iter()
            .filter(|item| !matches!(item.node.value, Value::Null))
            .filter_map(|item| read(self, item))
            .collect()
    }

    /// Returns the items of a list, or reports `message`.
    fn items<'t>(&mut self, item: &Item<'t>, message: &str) -> Option<Vec<Item<'t>>> {
        let Value::List(nodes) = &item.node.value else {
            self.report(item, message);
            return None;
        };
        let locate = |(index, node)| Item {
            key: format!("{}[{index}]", item.key),
            node,
        };
        Some(nodes.iter().enumerate().map(locate).collect())
    }

    /// Reads the string under `key`. An empty one counts as not set.
    fn text(&mut self, map: &mut Map<'_>, key: &str) -> Option<String> {
        let item = map.take(key)?;
        self.string(&item).filter(|text| !text.is_empty()).map(str::to_owned)
    }

    /// Reads the regex under `key`. An empty string counts as not set.
    fn optional_regex(&mut self, map: &mut Map<'_>, key: &str) -> Option<Regex> {
        let is_unset = map.is_unset(key);
        let item = map.take(key)?;
        if is_unset { None } else { self.regex(&item) }
    }

    /// Reads a string.
    fn string<'t>(&mut self, item: &Item<'t>) -> Option<&'t str> {
        let text = item.node.text();
        if text.is_none() {
            self.report(item, "must be a string");
        }
        text
    }

    /// Reads `true` or `false`.
    fn boolean(&mut self, item: &Item<'_>) -> Option<bool> {
        let value = item.node.boolean();
        if value.is_none() {
            self.report(item, "must be true or false, without quotes");
        }
        value
    }

    /// Reads a regex literal.
    fn regex(&mut self, item: &Item<'_>) -> Option<Regex> {
        let Some(literal) = item.node.text() else {
            self.report(item, "must be one regex, such as '/^fix/i'");
            return None;
        };
        // YAML and JSON read "\b" as a backspace. No commit has one, so the regex would never match.
        if literal.contains('\u{8}') {
            self.report(
                item,
                "has a backspace character, because \"\\b\" in double quotes means one. Put the regex in single quotes",
            );
            return None;
        }
        parse_regex(literal)
            .inspect_err(|error| self.report(item, error.to_string()))
            .ok()
    }

    /// Reads one of the names that `T` knows.
    fn name<T: for<'de> Deserialize<'de>>(&mut self, item: &Item<'_>) -> Option<T> {
        let name = self.string(item)?;
        let error: NameError = match T::deserialize(name.into_deserializer()) {
            Ok(value) => return Some(value),
            Err(error) => error,
        };
        // "unknown variant `<name>`, expected `<one>` or `<other>`"
        let error = error.to_string();
        let names = error
            .rsplit_once("expected ")
            .map_or("a known name", |(_, names)| names);
        self.report(item, format!("must be {names}"));
        None
    }

    /// Reads a map with one entry that holds a string, or reports `message`.
    fn pair(&mut self, item: &Item<'_>, message: &str) -> Option<(String, String)> {
        if let Value::Map(entries) = &item.node.value
            && entries.len() == 1
            && let Some((key, node)) = entries.first_key_value()
            && let Some(value) = node.text()
        {
            return Some((key.clone(), value.to_owned()));
        }
        self.report(item, message);
        None
    }
}

/// Tells whether `text` is an `http` or `https` URL. The parser repairs some mistakes, such as a slash too few or too
/// many, or a space, but the config keeps the text as written, so check these here.
fn is_web_url(text: &str) -> bool {
    let Some((scheme, rest)) = text.split_once("://") else {
        return false;
    };
    let is_web = scheme.eq_ignore_ascii_case("https") || scheme.eq_ignore_ascii_case("http");
    is_web && !rest.starts_with(['/', '\\']) && !text.contains(char::is_whitespace) && Url::parse(text).is_ok()
}

/// Tells whether `text` can be one plain email address, and not a list or `Name <address>`.
fn is_email(text: &str) -> bool {
    let is_part =
        |part: &str| !part.is_empty() && !part.contains(|char: char| char.is_whitespace() || "@<>,;".contains(char));
    text.split_once('@')
        .is_some_and(|(user, host)| is_part(user) && is_part(host))
}
