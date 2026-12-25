//! Runs the rules over one commit.

use super::{Commit, Condition};

#[cfg(test)]
mod tests;

/// One routing rule: when its condition holds for a commit, its actions run.
#[derive(Debug, Clone)]
pub struct Rule {
    /// Names the rule in the output: its `name`, or `routing[<index>]` when it has none.
    pub id: String,
    /// The optional `name` from the config.
    pub name: Option<String>,
    /// The condition. An empty [`Condition::All`] matches every commit.
    pub when: Condition,
    /// The actions, in the order they run.
    pub actions: Vec<Action>,
}

/// One thing a matching rule does with the commit.
#[derive(Debug, Clone, PartialEq, Eq)]
pub enum Action {
    /// Adds the commit to the group with this name.
    AddGroup(String),
    /// Adds this label to the commit.
    Tag(String),
    /// Fails the release gate for this reason. The rules go on.
    Fail(String),
    /// Drops the commit from the notes and stops at once.
    Skip,
    /// Stops the later rules. The other actions of its own rule still run.
    Break,
}

/// What the rules decided for one commit. Each list is in the order the rules added to it, without duplicates.
#[derive(Debug, Clone, Default, PartialEq, Eq)]
pub struct Outcome<'a> {
    /// Whether a rule skipped the commit. It then has no groups and no tags, but it keeps the failures recorded before
    /// the skip. The caller must show a commit with a failure, even a skipped one.
    pub skipped: bool,
    /// The groups the commit joined.
    pub groups: Vec<&'a str>,
    /// The labels the commit got.
    pub tags: Vec<&'a str>,
    /// The reasons why the commit fails the release gate.
    pub failures: Vec<&'a str>,
    /// What each matching rule did, in rule order.
    pub steps: Vec<Step<'a>>,
}

/// What one matching rule did. Something that an earlier action already added is not listed again.
#[derive(Debug, Clone, Default, PartialEq, Eq)]
pub struct Step<'a> {
    /// The [`Rule::id`] of the rule.
    pub rule_id: &'a str,
    /// The groups the rule added.
    pub added_groups: Vec<&'a str>,
    /// The labels the rule added.
    pub added_tags: Vec<&'a str>,
    /// The failure reasons the rule added.
    pub added_failures: Vec<&'a str>,
    /// Whether the rule stopped the later rules, with a skip or a break.
    pub stopped: bool,
}

/// Runs `rules` over `commit`, in order, until one of them stops the run.
#[must_use]
pub fn classify<'a>(rules: &'a [Rule], commit: &Commit<'_>) -> Outcome<'a> {
    let mut outcome = Outcome::default();
    for rule in rules.iter().filter(|rule| rule.when.holds(commit)) {
        let mut step = Step {
            rule_id: &rule.id,
            ..Step::default()
        };
        for action in &rule.actions {
            match action {
                Action::AddGroup(group) => add_new(group, &mut outcome.groups, &mut step.added_groups),
                Action::Tag(tag) => add_new(tag, &mut outcome.tags, &mut step.added_tags),
                Action::Fail(reason) => add_new(reason, &mut outcome.failures, &mut step.added_failures),
                Action::Break => step.stopped = true,
                Action::Skip => {
                    step.stopped = true;
                    outcome.skipped = true;
                    break;
                }
            }
        }
        let stopped = step.stopped;
        outcome.steps.push(step);
        if stopped {
            break;
        }
    }
    if outcome.skipped {
        outcome.groups.clear();
        outcome.tags.clear();
    }
    outcome
}

/// Adds `value` to the commit's list and to the step's list, unless the commit already has it.
fn add_new<'a>(value: &'a str, all: &mut Vec<&'a str>, added: &mut Vec<&'a str>) {
    if !all.contains(&value) {
        all.push(value);
        added.push(value);
    }
}
