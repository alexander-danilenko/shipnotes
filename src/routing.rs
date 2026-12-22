//! Sorts commits into groups with the ordered rules of the config, and records what each rule did.
//!
//! The config module builds the [`Rule`]s, and the notes builder runs [`classify()`] on each commit. This module does
//! no I/O: a [`Commit`] here is only the part of a commit that a rule can see.

mod classify;
mod condition;
mod regex_literal;

pub use classify::{Action, Outcome, Rule, Step, classify};
pub use condition::{BoolTest, Condition, DEFINITIONS, Definition, RegexTest, ValueKind};
pub use regex_literal::{RegexLiteralError, parse_regex};

/// What the rules can see of one commit.
#[derive(Debug, Clone, Default)]
pub struct Commit<'a> {
    /// The first line of the commit message.
    pub subject: &'a str,
    /// The whole commit message, the subject included.
    pub body: &'a str,
    /// Whether git shows that the change is already in an earlier release.
    pub already_shipped: bool,
    /// The tickets the commit carries. Empty when Jira is off.
    pub tickets: Vec<Ticket<'a>>,
}

/// What the rules can see of one ticket. A text is empty when Jira did not return it.
#[derive(Debug, Clone, Default)]
pub struct Ticket<'a> {
    /// The label of the ticket's status, such as `In review`.
    pub status: &'a str,
    /// The ticket's summary.
    pub title: &'a str,
    /// The key of the ticket's project, such as `FE`.
    pub project_key: &'a str,
    /// The name of the project as the notes show it.
    pub project_name: &'a str,
    /// Whether `jira.filter.jql` returned the ticket. True for every ticket when no JQL is set.
    pub in_filter: bool,
}
