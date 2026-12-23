//! The tickets of a release: which keys the commits carry, and what the notes say about each ticket.

use std::collections::{BTreeMap, BTreeSet};

use regex::Regex;
use url::{Url, form_urlencoded};

use super::model::Ticket;
use crate::commit::Commit;
use crate::issue::{Issue, Timestamp};
use crate::routing;

#[cfg(test)]
mod tests;

/// Finds the ticket keys in a commit.
#[derive(Debug, Clone)]
pub struct TicketPatterns {
    /// Finds keys in the first line of the message.
    pub subject: Regex,
    /// Also finds keys in the full message, when it is set.
    pub body: Option<Regex>,
}

impl TicketPatterns {
    /// Returns every ticket key that `commits` carry: the tickets to load before [`build()`](super::build).
    #[must_use]
    pub fn keys_of_all(&self, commits: &[Commit]) -> BTreeSet<String> {
        commits.iter().flat_map(|commit| self.keys(commit)).collect()
    }

    /// Lists the keys that `commit` carries, without duplicates: first those of the subject, then those of the body.
    ///
    /// A key is the first group of the pattern, or the whole match when the pattern has no group. It is in upper case,
    /// as in Jira, because a pattern that ignores case can find `fe-1`.
    pub(super) fn keys(&self, commit: &Commit) -> Vec<String> {
        let mut keys = Vec::new();
        for (pattern, text) in [
            (Some(&self.subject), &commit.topic),
            (self.body.as_ref(), &commit.message),
        ] {
            let Some(pattern) = pattern else { continue };
            let group = usize::from(pattern.captures_len() > 1);
            for found in pattern.captures_iter(text) {
                let key = found.get(group).map_or("", |key| key.as_str()).trim().to_uppercase();
                if !key.is_empty() && !keys.contains(&key) {
                    keys.push(key);
                }
            }
        }
        keys
    }
}

/// What the notes need from Jira: the settings of the user, and what the caller loaded.
#[derive(Debug, Clone)]
pub struct Jira {
    /// Finds the ticket keys in the commits.
    pub patterns: TicketPatterns,
    /// The configured projects, in the order of the output.
    pub projects: Vec<ProjectName>,
    /// The aliases of the configured fields, in the order of the output. Every ticket has each of them.
    pub fields: Vec<String>,
    /// The web address of the Jira site. The links use only its scheme, host and port.
    pub site: Url,
    /// The loaded tickets: those that the commits carry and those in `filter_keys`, as far as Jira returned them.
    pub issues: Vec<Issue>,
    /// The keys that the filter query returned, or `None` when there is no query. An empty set means that the query
    /// matched nothing, so every ticket is outside the release.
    pub filter_keys: Option<BTreeSet<String>>,
}

/// The name that the user gives to a Jira project.
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct ProjectName {
    /// The project key, such as `FE`.
    pub key: String,
    /// The name to show.
    pub name: String,
}

impl Jira {
    /// Returns the root of the Jira site, without a slash at the end. A path or a password in `site` is not in it.
    pub(super) fn site_root(&self) -> String {
        self.site.origin().ascii_serialization()
    }

    /// Returns the page of the tickets that `jql` finds, or `""` when there is no query.
    pub(super) fn filter_url(&self, jql: &str) -> String {
        if jql.is_empty() {
            return String::new();
        }
        let query: String = form_urlencoded::byte_serialize(jql.as_bytes()).collect();
        format!("{}/issues/?jql={query}", self.site_root())
    }

    /// Works out what the notes say about each ticket that a commit carries or the filter returned, oldest first.
    ///
    /// Tickets with an unknown creation time come last. The key decides between equal times, with its number compared
    /// as a number, so that `FE-9` comes before `FE-10`.
    pub(super) fn resolve(&self, carried: &BTreeSet<&str>) -> Vec<ResolvedTicket> {
        let issues: BTreeMap<&str, &Issue> = self.issues.iter().map(|issue| (issue.key.as_str(), issue)).collect();
        let not_returned = Issue::default();
        let filtered = self.filter_keys.iter().flatten().map(String::as_str);
        let keys: BTreeSet<&str> = carried.iter().copied().chain(filtered).collect();
        let mut tickets: Vec<_> = keys
            .into_iter()
            .map(|key| {
                let issue = issues.get(key).copied().unwrap_or(&not_returned);
                self.resolve_one(key, issue, carried.contains(key))
            })
            .collect();
        tickets.sort_by(|a, b| a.age_order().cmp(&b.age_order()));
        tickets
    }

    /// Works out what the notes say about the ticket `key`.
    fn resolve_one(&self, key: &str, issue: &Issue, is_carried: bool) -> ResolvedTicket {
        let project = if issue.project.is_empty() {
            project_of(key)
        } else {
            &issue.project
        };
        // An override can append a project that the config already names, so the last name wins.
        let configured_name = self.projects.iter().rfind(|configured| configured.key == project);
        let project_name = [
            configured_name.map_or("", |configured| &configured.name),
            &issue.project_name,
        ]
        .into_iter()
        .find(|name| !name.is_empty())
        .unwrap_or(project);
        ResolvedTicket {
            created: issue.created.as_ref().map(Timestamp::unix_seconds),
            project_name: project_name.to_owned(),
            ticket: Ticket {
                key: key.to_owned(),
                project: project.to_owned(),
                title: issue.title.clone(),
                status: issue.status.clone(),
                created_at: issue
                    .created
                    .as_ref()
                    .map_or_else(String::new, |created| created.as_str().to_owned()),
                url: format!("{}/browse/{key}", self.site_root()),
                match_filter: self.filter_keys.as_ref().is_none_or(|keys| keys.contains(key)),
                missing_in_range: !is_carried,
                commits: Vec::new(),
                tags: Vec::new(),
                fields: self
                    .fields
                    .iter()
                    .map(|alias| (alias.clone(), issue.fields.get(alias).cloned().unwrap_or_default()))
                    .collect(),
            },
        }
    }
}

/// Everything known about one ticket before the commits are added to it. The routing and the notes read the same
/// answers.
#[derive(Debug)]
pub(super) struct ResolvedTicket {
    /// When the ticket was created, in seconds since 1970.
    created: Option<i64>,
    /// The configured name of its project, else the name in Jira, else the project key.
    pub(super) project_name: String,
    /// The ticket as the notes show it, still without commits and tags.
    pub(super) ticket: Ticket,
}

impl ResolvedTicket {
    /// Returns what the routing rules see of the ticket.
    pub(super) fn for_routing(&self) -> routing::Ticket<'_> {
        routing::Ticket {
            status: &self.ticket.status,
            title: &self.ticket.title,
            project_key: &self.ticket.project,
            project_name: &self.project_name,
            in_filter: self.ticket.match_filter,
        }
    }

    /// Returns the values that put tickets in order, oldest first.
    fn age_order(&self) -> (bool, Option<i64>, &str, u64) {
        let key = self.ticket.key.as_str();
        let (project, number) = key
            .rsplit_once('-')
            .and_then(|(project, number)| Some((project, number.parse().ok()?)))
            .unwrap_or((key, 0));
        (self.created.is_none(), self.created, project, number)
    }
}

/// Returns the project that a ticket key names: the part before the last dash, or the whole key when there is none.
fn project_of(key: &str) -> &str {
    match key.rsplit_once('-') {
        Some((project, _)) if !project.is_empty() => project,
        _ => key,
    }
}
