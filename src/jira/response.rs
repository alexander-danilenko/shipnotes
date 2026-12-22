//! The JSON of the Jira API, reduced to what the notes use. Jira can send `null` for a value that it does not have.
//!
//! A text with one half of a surrogate pair (`"\ud83d"`) is an error here. Version 1 put U+FFFD in its place.

use std::collections::BTreeMap;

use serde::Deserialize;

use crate::issue::{self, Timestamp};

/// One page of search results.
#[derive(Debug, Deserialize)]
#[serde(rename_all = "camelCase")]
pub(super) struct Page {
    /// The tickets on this page. The function makes a missing list an error: then the answer is not from Jira.
    #[serde(deserialize_with = "Option::deserialize")]
    pub(super) issues: Option<Vec<Issue>>,
    /// Asks for the next page. The last page has none.
    pub(super) next_page_token: Option<String>,
}

/// One ticket.
#[derive(Debug, Deserialize)]
pub(super) struct Issue {
    /// The key, such as `PROJ-123`.
    pub(super) key: String,
    /// The fields that the search asked for.
    fields: Option<Fields>,
}

/// The fields of a ticket.
#[derive(Debug, Default, Deserialize)]
struct Fields {
    /// The title.
    summary: Option<String>,
    /// The workflow status.
    status: Option<Status>,
    /// When the ticket was created, such as `2026-01-15T10:30:00.000+0200`.
    created: Option<String>,
    /// The project of the ticket.
    project: Option<Project>,
}

/// A workflow status.
#[derive(Debug, Deserialize)]
struct Status {
    /// The label.
    name: Option<String>,
}

/// A project.
#[derive(Debug, Default, Deserialize)]
struct Project {
    /// The key, such as `PROJ`.
    key: Option<String>,
    /// The display name.
    name: Option<String>,
}

impl From<Issue> for issue::Issue {
    fn from(Issue { key, fields }: Issue) -> Self {
        let fields = fields.unwrap_or_default();
        let project = fields.project.unwrap_or_default();
        Self {
            key,
            title: fields.summary.unwrap_or_default(),
            status: fields.status.and_then(|status| status.name).unwrap_or_default(),
            project: project.key.unwrap_or_default(),
            project_name: project.name.unwrap_or_default(),
            // A date that cannot be read must not stop the run: the ticket comes last.
            created: fields.created.as_deref().and_then(Timestamp::parse),
            fields: BTreeMap::new(),
        }
    }
}

/// Why Jira refused a request, in its own words.
#[derive(Debug, Default, Deserialize)]
#[serde(default, rename_all = "camelCase")]
struct Refusal {
    /// The reasons, such as an error in the query.
    error_messages: Option<Vec<String>>,
    /// The reasons that belong to one field.
    errors: Option<BTreeMap<String, String>>,
    /// Less important remarks.
    warning_messages: Option<Vec<String>>,
}

/// Returns the reasons in the `body` of a refused request, the most important first. Another body has none.
pub(super) fn reasons(body: &[u8]) -> Vec<String> {
    let refusal: Refusal = serde_json::from_slice(body).unwrap_or_default();
    let mut reasons = refusal.error_messages.unwrap_or_default();
    reasons.extend(refusal.errors.into_iter().flatten().map(|(_, reason)| reason));
    reasons.extend(refusal.warning_messages.into_iter().flatten());
    reasons
}
