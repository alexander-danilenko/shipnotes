//! The conditions of a rule, and the table that defines each condition key of the config.

use regex::Regex;

use super::{Commit, Ticket};

#[cfg(test)]
mod tests;

/// A condition on a commit, as a tree.
#[derive(Debug, Clone)]
pub enum Condition {
    /// Holds when every condition in it holds, so an empty one always holds.
    All(Vec<Self>),
    /// Holds when at least one condition in it holds.
    Any(Vec<Self>),
    /// Holds when the condition in it does not.
    Not(Box<Self>),
    /// The test of a [`ValueKind::Regex`] key, with the regex from the config.
    Regex(RegexTest, Regex),
    /// The test of a [`ValueKind::Bool`] key, with the wanted value from the config.
    Bool(BoolTest, bool),
}

impl Condition {
    /// Tells whether the condition is true for `commit`.
    #[must_use]
    pub fn holds(&self, commit: &Commit<'_>) -> bool {
        match self {
            Self::All(conditions) => conditions.iter().all(|condition| condition.holds(commit)),
            Self::Any(conditions) => conditions.iter().any(|condition| condition.holds(commit)),
            Self::Not(condition) => !condition.holds(commit),
            Self::Regex(test, regex) => test(commit, regex),
            Self::Bool(test, wanted) => test(commit, *wanted),
        }
    }
}

/// Tests a commit against a regex.
pub type RegexTest = fn(&Commit<'_>, &Regex) -> bool;

/// Tests a commit against a wanted value.
pub type BoolTest = fn(&Commit<'_>, bool) -> bool;

/// The type of value that a condition key takes, with the test that makes a [`Condition`] of that value.
#[derive(Debug, Clone, Copy)]
pub enum ValueKind {
    /// One regex literal, for [`Condition::Regex`].
    Regex(RegexTest),
    /// `true` or `false`, for [`Condition::Bool`].
    Bool(BoolTest),
}

/// Everything there is to know about one condition key.
#[derive(Debug, Clone, Copy)]
pub struct Definition {
    /// The key in a routing rule, such as `subject`.
    pub key: &'static str,
    /// Tells users what the condition does, in the config schema.
    pub description: &'static str,
    /// Whether the condition reads tickets, so that it needs `jira.enabled`.
    pub needs_jira: bool,
    /// The value it takes.
    pub value: ValueKind,
}

impl Definition {
    /// Returns the definition of a condition key, or `None` when there is no such condition.
    #[must_use]
    pub fn find(key: &str) -> Option<&'static Self> {
        DEFINITIONS.iter().find(|definition| definition.key == key)
    }
}

/// Every condition key, in the order the docs present them. A new entry here is all that a new condition needs.
/// `and`, `or` and `not` are not in the table, because their values are conditions.
pub const DEFINITIONS: &[Definition] = &[
    Definition {
        key: "subject",
        description: "The first line of the commit message matches the regex.",
        needs_jira: false,
        value: ValueKind::Regex(|commit, regex| regex.is_match(commit.subject)),
    },
    Definition {
        key: "body",
        description: "The whole commit message matches the regex; use the m flag to anchor ^ and $ at each line.",
        needs_jira: false,
        value: ValueKind::Regex(|commit, regex| regex.is_match(commit.body)),
    },
    Definition {
        key: "already_shipped",
        description: "true: the change already shipped in an earlier release (a cherry-pick copy is on the shipped \
            ref, or another commit in the range carries it); false: it did not.",
        needs_jira: false,
        value: ValueKind::Bool(|commit, wanted| commit.already_shipped == wanted),
    },
    Definition {
        key: "ticket_filter_match",
        description: "true: any of the commit's tickets was returned by jira.filter.jql; false: any of them was not. \
            With no JQL set, every ticket counts as returned.",
        needs_jira: true,
        value: ValueKind::Bool(|commit, wanted| commit.tickets.iter().any(|ticket| ticket.in_filter == wanted)),
    },
    Definition {
        key: "ticket_status_label",
        description: "Any of the commit's tickets has a status label the regex matches, such as /^done$/i.",
        needs_jira: true,
        value: ValueKind::Regex(|commit, regex| any_ticket_matches(commit, regex, |ticket| ticket.status)),
    },
    Definition {
        key: "ticket_title",
        description: "Any of the commit's tickets has a summary the regex matches.",
        needs_jira: true,
        value: ValueKind::Regex(|commit, regex| any_ticket_matches(commit, regex, |ticket| ticket.title)),
    },
    Definition {
        key: "ticket_project_code",
        description: "Any of the commit's tickets is in a project whose key the regex matches, such as /^FE$/.",
        needs_jira: true,
        value: ValueKind::Regex(|commit, regex| any_ticket_matches(commit, regex, |ticket| ticket.project_key)),
    },
    Definition {
        key: "ticket_project_name",
        description: "Any of the commit's tickets is in a project whose name (jira.projects, then Jira's own name) \
            the regex matches.",
        needs_jira: true,
        value: ValueKind::Regex(|commit, regex| any_ticket_matches(commit, regex, |ticket| ticket.project_name)),
    },
];

/// Tells whether `regex` matches one text of at least one ticket. An empty text never matches, so a regex such as
/// `/.*/` does not catch a ticket that has no data.
fn any_ticket_matches(commit: &Commit<'_>, regex: &Regex, text: for<'a> fn(&Ticket<'a>) -> &'a str) -> bool {
    commit
        .tickets
        .iter()
        .map(text)
        .any(|text| !text.is_empty() && regex.is_match(text))
}
