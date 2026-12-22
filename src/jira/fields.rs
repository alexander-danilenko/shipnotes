//! The fields that `jira.fields` lists: finds each one in Jira, and makes one readable text of each value.
//!
//! Nothing here stops the run. A field that cannot be loaded is blank, and a problem says why.

use std::collections::{BTreeMap, BTreeSet};

use serde::Deserialize;
use serde_json::value::RawValue;

use super::{Error, response};
use crate::config::JiraField;

/// How many lists and objects can be inside each other in one value. Without a limit, a strange value could use up the
/// stack and crash the program.
const MAX_DEPTH: usize = 128;

/// The configured fields that the tickets get, and what is wrong with the others.
#[derive(Debug, Default)]
pub(super) struct Fields<'a> {
    /// One field for each usable alias, in the order of the config.
    wanted: Vec<Wanted<'a>>,
    /// One line for each entry of the config that is skipped or blank.
    problems: Vec<String>,
}

/// One field with a usable alias.
#[derive(Debug)]
struct Wanted<'a> {
    /// The entry of the config.
    entry: &'a JiraField,
    /// The ID in Jira. Without it, the field is blank.
    id: Option<String>,
    /// Whether a value already had a problem, because the same one on every ticket is told once.
    is_reported: bool,
}

impl<'a> Fields<'a> {
    /// Takes the entries that have a usable alias. When an alias repeats, the first entry wins.
    pub(super) fn new(entries: &'a [JiraField]) -> Self {
        let mut fields = Self::default();
        let mut aliases = BTreeSet::new();
        for entry in entries {
            if !is_template_name(&entry.alias) {
                fields.problems.push(problem(
                    entry,
                    "this entry is skipped, because a template cannot read the alias. Start it with a lowercase \
                     letter, and use only lowercase letters, digits and _",
                ));
            } else if aliases.insert(&entry.alias) {
                fields.wanted.push(Wanted {
                    entry,
                    id: None,
                    is_reported: false,
                });
            } else {
                let message = "this entry is skipped, because an earlier one has the same alias";
                fields.problems.push(problem(entry, message));
            }
        }
        fields
    }

    /// Tells whether no field needs a look into Jira.
    pub(super) fn is_empty(&self) -> bool {
        self.wanted.is_empty()
    }

    /// Finds the ID of each field in the list of all fields in Jira: by its exact ID, or else by its exact name.
    pub(super) fn resolve(&mut self, listed: Result<Vec<response::Field>, Error>) {
        let listed = listed.map_err(|error| {
            // The other lines are help for an error that stops the run.
            let reason = error.to_string().lines().next().unwrap_or_default().to_owned();
            format!("shipnotes could not get the list of Jira fields: {reason}")
        });
        for field in &mut self.wanted {
            let id = listed
                .as_deref()
                .map_err(Clone::clone)
                .and_then(|listed| find(&field.entry.field, listed));
            match id {
                Ok(id) => field.id = Some(id),
                Err(message) => self.problems.push(problem(field.entry, &message)),
            }
        }
    }

    /// Lists the Jira fields that a search must return: the `built_in` ones and those found here, each one once.
    pub(super) fn search_list(&self, built_in: &str) -> String {
        let mut ids: Vec<&str> = built_in.split(',').collect();
        for id in self.wanted.iter().filter_map(|field| field.id.as_deref()) {
            if !ids.contains(&id) {
                ids.push(id);
            }
        }
        ids.join(",")
    }

    /// Returns the values of one ticket by alias. Every usable alias is there.
    pub(super) fn read(&mut self, issue: &response::Issue) -> BTreeMap<String, String> {
        let mut values = BTreeMap::new();
        for field in &mut self.wanted {
            let raw = field.id.as_deref().and_then(|id| issue.field(id));
            let value = raw
                .map_or_else(|| Ok(String::new()), |raw| readable(raw, MAX_DEPTH))
                .unwrap_or_else(|message| {
                    if !field.is_reported {
                        field.is_reported = true;
                        self.problems.push(problem(field.entry, &message));
                    }
                    String::new()
                });
            values.insert(field.entry.alias.clone(), value);
        }
        values
    }

    /// Returns the usable aliases, and the problems.
    pub(super) fn into_parts(self) -> (Vec<String>, Vec<String>) {
        let aliases = self.wanted.iter().map(|field| field.entry.alias.clone()).collect();
        (aliases, self.problems)
    }
}

/// Tells whether a template can read `alias` as `ticket.fields.<alias>`. The schema of the config has the same rule.
fn is_template_name(alias: &str) -> bool {
    alias.starts_with(|first: char| first.is_ascii_lowercase())
        && alias
            .chars()
            .all(|char| char.is_ascii_lowercase() || char.is_ascii_digit() || char == '_')
}

/// Writes a problem with its place in the config, in one line. An alias that is not usable can have a line break.
fn problem(entry: &JiraField, message: &str) -> String {
    format!("{} ({}): {message}", entry.alias.escape_debug(), entry.source)
}

/// Returns the ID of the field that the user `wanted`, or why there is none.
fn find(wanted: &str, listed: &[response::Field]) -> Result<String, String> {
    if listed.iter().any(|field| field.id.as_deref() == Some(wanted)) {
        return Ok(wanted.to_owned());
    }
    let named: Vec<&str> = listed
        .iter()
        .filter(|field| field.name.as_deref() == Some(wanted))
        .filter_map(|field| field.id.as_deref())
        .collect();
    match named.as_slice() {
        [id] => Ok((*id).to_owned()),
        [] => Err(format!("Jira has no field with the ID or the name {wanted:?}")),
        _ => Err(format!(
            "more than one Jira field has this name. Use one of the IDs: {}",
            named.join(", ")
        )),
    }
}

/// Makes one text of a value, or says why it cannot.
///
/// It works on the JSON text and not on a parsed `Value`, which rounds a long number and refuses a very large one.
/// `depth` is how many more levels it can go down.
fn readable(raw: &RawValue, depth: usize) -> Result<String, String> {
    let Some(depth) = depth.checked_sub(1) else {
        return Err("the value is nested too deeply".to_owned());
    };
    let json = raw.get();
    match json.as_bytes().first() {
        Some(b'"') => parse(raw),
        Some(b'[') => {
            let items: Vec<&RawValue> = parse(raw)?;
            // One unreadable item makes the whole list unreadable, because half a list looks complete.
            let mut texts = items
                .into_iter()
                .map(|item| readable(item, depth))
                .collect::<Result<Vec<_>, _>>()?;
            texts.retain(|text| !text.is_empty());
            Ok(texts.join(", "))
        }
        Some(b'{') => readable_object(&parse(raw)?, depth),
        Some(b't' | b'f') => Ok(json.to_owned()),
        Some(b'n') => Ok(String::new()),
        _ => Ok(readable_number(json)),
    }
}

/// Parses a part of an answer. The answer is JSON, but a text in it can still have half a surrogate pair.
fn parse<'a, T: Deserialize<'a>>(raw: &'a RawValue) -> Result<T, String> {
    serde_json::from_str(raw.get()).map_err(|reason| format!("the value cannot be read ({reason})"))
}

/// Shows an object by the first of its keys that is meant for people. That is never its ID or its URL.
fn readable_object(object: &BTreeMap<String, &RawValue>, depth: usize) -> Result<String, String> {
    if object.get("type").is_some_and(|kind| kind.get() == "\"doc\"") {
        return Err("shipnotes cannot show rich text yet".to_owned());
    }
    ["displayName", "name", "value", "key"]
        .into_iter()
        .filter_map(|key| object.get(key))
        .find(|value| value.get() != "null")
        .map_or_else(
            || Err("the value has no displayName, name, value or key to show".to_owned()),
            |value| readable(value, depth),
        )
}

/// Writes a number without an exponent and without `.0`. A whole number that fits in 64 bits keeps every digit.
fn readable_number(json: &str) -> String {
    if let Ok(whole) = json.parse::<i64>() {
        return whole.to_string();
    }
    match json.parse::<f64>() {
        Ok(number) if number.is_finite() => number.to_string(),
        _ => json.to_owned(),
    }
}

#[cfg(test)]
mod tests;
