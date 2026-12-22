//! The typed config.
//!
//! The field names are the keys of the config file, and the doc comments here are the descriptions in its JSON Schema.
//! So write them for the users of the file, and name keys, not Rust items.

use std::fmt;

use regex::Regex;
use schemars::JsonSchema;
use serde::Deserialize;

use super::schema;
use super::tree::Source;
use crate::routing::Rule;

/// The `.shipnotes.toml` and `.shipnotes.local.toml` config files. They are layered over the built-in defaults in
/// `templates/default.toml`, which also explains every key. shipnotes itself decides what is valid: this schema gives
/// editors completion and early hints.
#[derive(Debug, Clone, Default, JsonSchema)]
#[schemars(title = "shipnotes config", deny_unknown_fields)]
pub struct Config {
    /// Env files whose variables join the environment, so that `SHIPNOTES_*` values can live in them. The first file
    /// that sets a variable wins, and a real environment variable wins over every file. A relative path starts at the
    /// folder of the config file, `~/` is the home folder, and a missing file is skipped.
    pub env_files: Vec<String>,
    /// The groups of the notes, in output order.
    pub groups: Vec<Group>,
    /// The rules that sort commits into groups, in the order they run. Every condition of a rule must hold for its
    /// actions to run.
    #[schemars(schema_with = "schema::routing")]
    pub routing: Vec<Rule>,
    /// Steps that rewrite the topic and the body of each commit after routing. A listed step is on. The order does not
    /// matter.
    #[schemars(extend("uniqueItems" = true))]
    pub preprocessors: Vec<Preprocessor>,
    /// Checks of the release gate for the whole run. When one finds something, shipnotes still writes the notes, and
    /// then exits with code 2. For a check on a commit, use the `fail` action of a routing rule.
    #[schemars(extend("uniqueItems" = true))]
    pub fail_on: Vec<FailCheck>,
    /// The Jira connection, and how commits are tied to tickets. Nothing here is used unless `enabled` is true.
    pub jira: Jira,
    /// Where the range of the release starts, and which ref holds the work that already shipped.
    pub git: Git,
    /// The repository for the links to commits and pull requests.
    pub github: Github,
    /// The Markdown output, which is the default format.
    pub markdown: Markdown,
}

/// One group of the notes.
#[derive(Debug, Clone, PartialEq, Eq, JsonSchema)]
#[schemars(deny_unknown_fields)]
pub struct Group {
    /// The name, which `add_group` refers to.
    #[schemars(length(min = 1))]
    pub name: String,
    /// A note for the readers of the config. It is not in the output.
    pub description: Option<String>,
}

/// A step that rewrites the text of commits.
#[derive(Debug, Clone, Copy, PartialEq, Eq, Deserialize, JsonSchema)]
#[serde(rename_all = "snake_case")]
pub enum Preprocessor {
    /// Turns `(#123)` and short commit hashes into Markdown links, for the pull requests and commits that exist on
    /// GitHub. It needs a github.com repository.
    GithubMarkdownLinks,
    /// Turns the ticket keys of the commit into Markdown links to the tickets. It needs `jira.enabled`.
    JiraMarkdownLinks,
}

/// A check of the release gate for the whole run.
#[derive(Debug, Clone, Copy, PartialEq, Eq, Deserialize, JsonSchema)]
#[serde(rename_all = "snake_case")]
pub enum FailCheck {
    /// Fails for each ticket that `jira.filter.jql` returned and no commit in the range carries. It needs
    /// `jira.enabled` and `jira.filter.jql`.
    MissingTickets,
    /// Fails for each commit that no routing rule put in a group.
    Ungrouped,
}

/// The `jira` table.
#[derive(Debug, Clone, Default, JsonSchema)]
#[schemars(deny_unknown_fields)]
pub struct Jira {
    /// Loads the tickets from Jira.
    pub enabled: bool,
    /// The Jira site, such as `https://acme.atlassian.net`. Required when Jira is enabled.
    #[schemars(regex(pattern = r"^((https?://|\$).+)?$"))]
    pub base_url: Option<String>,
    /// The email of the Jira account. Required when Jira is enabled. Keep it out of git: use `SHIPNOTES_JIRA_EMAIL` in
    /// an env file, or `.shipnotes.local.toml`.
    pub email: Option<String>,
    /// The Jira API token. Required when Jira is enabled. Keep it out of git: use `SHIPNOTES_JIRA_TOKEN` in an env
    /// file, or `.shipnotes.local.toml`.
    #[schemars(with = "String")]
    pub token: Option<Secret>,
    /// Finds the ticket keys in the subject of a commit, as `/pattern/flags`. Required when Jira is enabled.
    #[schemars(with = "String", regex(pattern = r"^(/.+/[ims]*)?$"))]
    pub commit_subject_regex: Option<Regex>,
    /// Finds the ticket keys in the whole message of a commit, as `/pattern/flags`. Not set by default, because the
    /// message of a squashed pull request can name many tickets.
    #[schemars(with = "String", regex(pattern = r"^(/.+/[ims]*)?$"))]
    pub commit_body_regex: Option<Regex>,
    /// The names of the Jira projects, in output order. Each one is a table with one entry: `{ KEY = "Name" }`.
    #[schemars(schema_with = "schema::projects")]
    pub projects: Vec<Project>,
    /// Jira fields to load for every ticket, in output order. Each one is a table with one entry:
    /// `{ alias = "field" }`. A template reads the alias. The field is a Jira field ID, such as `customfield_10002`,
    /// or an exact field name. A field that cannot be loaded is blank, with a warning.
    #[schemars(schema_with = "schema::jira_fields")]
    pub fields: Vec<JiraField>,
    /// Names the tickets of the release.
    pub filter: Filter,
}

impl Jira {
    /// Returns what the Jira client needs, or `None` when Jira is off.
    #[must_use]
    pub fn connection(&self) -> Option<Connection<'_>> {
        // The last gate made sure that an enabled Jira has all three.
        self.enabled.then_some(Connection {
            base_url: self.base_url.as_deref()?,
            email: self.email.as_deref()?,
            token: self.token.as_ref()?,
        })
    }

    /// Returns the query that names the tickets of the release. There is none when it is not set or Jira is off.
    #[must_use]
    pub fn filter_query(&self) -> Option<&str> {
        self.filter.jql.as_deref().filter(|_| self.enabled)
    }
}

/// How to reach Jira.
#[derive(Debug, Clone, Copy)]
pub struct Connection<'a> {
    /// The `http` or `https` URL of the site, as written in the config.
    pub base_url: &'a str,
    /// The email of the account.
    pub email: &'a str,
    /// The API token.
    pub token: &'a Secret,
}

/// The display name of a Jira project.
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct Project {
    /// The key, such as `FE`.
    pub key: String,
    /// The name in the notes.
    pub name: String,
}

/// A Jira field to load for every ticket.
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct JiraField {
    /// The key of the field in the notes.
    pub alias: String,
    /// The Jira field ID, or the exact name.
    pub field: String,
    /// Where the entry was set. Jira decides whether the field exists, so the warning about it comes later.
    pub source: Source,
}

/// The `jira.filter` table.
#[derive(Debug, Clone, Default, PartialEq, Eq, JsonSchema)]
#[schemars(deny_unknown_fields)]
pub struct Filter {
    /// The JQL query that returns the tickets of the release. Without it, every ticket matches.
    pub jql: Option<String>,
}

/// The `git` table.
#[derive(Debug, Clone, Default, PartialEq, Eq, JsonSchema)]
#[schemars(deny_unknown_fields)]
pub struct Git {
    /// The remote whose tags mark releases. Without it, the first remote.
    pub remote: Option<String>,
    /// The hash, branch or tag that the range starts after. Without it, the newest tag that `HEAD` contains.
    pub last_ref: Option<String>,
    /// The branch with the released work. Its cherry-picks show which commits already shipped. Without it, the default
    /// branch of the repository.
    pub shipped_ref: Option<String>,
}

/// The `github` table.
#[derive(Debug, Clone, Default, PartialEq, Eq, JsonSchema)]
#[schemars(deny_unknown_fields)]
pub struct Github {
    /// A URL, an SSH remote or `org/repo`. Without it, the git remote names the repository.
    pub repo: Option<String>,
}

/// The `markdown` table.
#[derive(Debug, Clone, Default, PartialEq, Eq, JsonSchema)]
#[schemars(deny_unknown_fields)]
pub struct Markdown {
    /// The `minijinja` template of the notes, usually a multi-line string. It reads the data that `--format=json`
    /// writes. The built-in template is in `templates/default.toml`. A template here replaces it whole.
    #[schemars(length(min = 1))]
    pub template: String,
}

/// A text that `Debug` does not show.
#[derive(Clone, PartialEq, Eq)]
pub struct Secret(String);

impl Secret {
    /// Hides `text`.
    pub(crate) fn new(text: impl Into<String>) -> Self {
        Self(text.into())
    }

    /// Returns the text. Do not log it.
    #[must_use]
    pub fn expose(&self) -> &str {
        &self.0
    }
}

impl fmt::Debug for Secret {
    fn fmt(&self, formatter: &mut fmt::Formatter<'_>) -> fmt::Result {
        formatter.write_str("[hidden]")
    }
}
