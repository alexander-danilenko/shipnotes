//! Reads the routing rules.

use std::collections::BTreeMap;

use super::{Decoder, Item, Table};
use crate::config::tree::Value;
use crate::routing::{Action, Condition, Definition, Rule, ValueKind};

#[cfg(test)]
mod tests;

/// What an action can be.
const ACTIONS: &str =
    r#"must be "skip", "break", { add_group = "<name>" }, { tag = "<name>" } or { fail = "<reason>" }"#;

/// Says in words what [`is_name`] checks.
const NAME_RULE: &str = "must have only lowercase letters, digits, _ and -, and start with a letter or a digit";

impl Decoder {
    /// Reads one rule. Each key other than `name` and `actions` is a condition, and all of them must hold.
    /// `names` maps each name to the key of the rule that has it.
    pub(super) fn rule(&mut self, item: Item<'_>, names: &mut BTreeMap<String, String>) -> Option<Rule> {
        let place = item.key.clone();
        self.table(item, |decoder, table| {
            let name = table
                .take("name")
                .and_then(|item| decoder.rule_name(&item, &place, names));
            if table.is_unset("actions") {
                let actions = table.locate("actions", None);
                decoder.report(&actions, "is required: a routing rule needs at least one action");
            }
            Rule {
                actions: decoder.list(table, "actions", |decoder, item| decoder.action(&item)),
                when: Condition::All(decoder.conditions(table)),
                id: name.clone().unwrap_or(place),
                name,
            }
        })
    }

    /// Reads the name of the rule at `place`. It must be unique.
    fn rule_name(&mut self, item: &Item<'_>, place: &str, names: &mut BTreeMap<String, String>) -> Option<String> {
        let name = self.string(item)?;
        if !is_name(name) {
            self.report(item, NAME_RULE);
            return None;
        }
        if let Some(first) = names.get(name) {
            self.report(item, format!("already names {first}. Each rule name must be unique"));
            return None;
        }
        names.insert(name.to_owned(), place.to_owned());
        Some(name.to_owned())
    }

    /// Reads one action.
    fn action(&mut self, item: &Item<'_>) -> Option<Action> {
        if let Value::String(word) = &item.node.value {
            match word.as_str() {
                "skip" => return Some(Action::Skip),
                "break" => return Some(Action::Break),
                _ => {}
            }
        }
        let (key, value) = self.pair(item, ACTIONS)?;
        let value = value.trim().to_owned();
        let message = match key.as_str() {
            "add_group" if !value.is_empty() => return Some(Action::AddGroup(value)),
            "add_group" => "add_group needs a group name",
            "fail" if !value.is_empty() => return Some(Action::Fail(value)),
            "fail" => "fail needs a reason",
            "tag" if is_name(&value) => return Some(Action::Tag(value)),
            "tag" => NAME_RULE,
            _ => ACTIONS,
        };
        self.report(item, message);
        None
    }

    /// Reads the keys that are left in `table`, each as a condition.
    fn conditions(&mut self, table: &mut Table<'_>) -> Vec<Condition> {
        let mut conditions = Vec::new();
        while let Some(key) = table.rest.keys().next().copied() {
            conditions.extend(table.take(key).and_then(|item| self.condition(key, item)));
        }
        conditions
    }

    /// Reads one condition.
    fn condition(&mut self, key: &str, item: Item<'_>) -> Option<Condition> {
        match key {
            "and" => return self.condition_list(&item).map(Condition::All),
            "or" => return self.condition_list(&item).map(Condition::Any),
            "not" => return self.condition_table(item).map(Box::new).map(Condition::Not),
            _ => {}
        }
        let Some(definition) = Definition::find(key) else {
            self.report(&item, "unknown key");
            return None;
        };
        if definition.needs_jira && self.is_jira_off {
            self.report(&item, "needs Jira. Set jira.enabled to true, or remove this condition");
        }
        match definition.value {
            ValueKind::Regex(test) => self.regex(&item).map(|regex| Condition::Regex(test, regex)),
            ValueKind::Bool(test) => self.boolean(&item).map(|wanted| Condition::Bool(test, wanted)),
        }
    }

    /// Reads the list of condition tables under `and` or `or`. An empty one is a mistake, not a rule for every commit.
    fn condition_list(&mut self, item: &Item<'_>) -> Option<Vec<Condition>> {
        const MESSAGE: &str = "must be a list with at least one table of conditions";
        let items = self.items(item, MESSAGE)?;
        if items.is_empty() {
            self.report(item, MESSAGE);
        }
        Some(
            items
                .into_iter()
                .filter_map(|item| self.condition_table(item))
                .collect(),
        )
    }

    /// Reads a table of conditions inside `and`, `or` or `not`. All of them must hold.
    fn condition_table(&mut self, item: Item<'_>) -> Option<Condition> {
        if matches!(&item.node.value, Value::Table(entries) if entries.is_empty()) {
            self.report(&item, "must have at least one condition");
        }
        self.table(item, Self::conditions).map(Condition::All)
    }
}

/// Tells whether `text` can name a rule or a tag. The schema has the same rule as a pattern.
fn is_name(text: &str) -> bool {
    let is_allowed = |char| matches!(char, 'a'..='z' | '0'..='9' | '_' | '-');
    !text.is_empty() && !text.starts_with(['_', '-']) && text.chars().all(is_allowed)
}
