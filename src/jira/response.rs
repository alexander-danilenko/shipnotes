//! The JSON of the Jira API, reduced to what the notes use. Jira can send `null` for a value that it does not have.
//!
//! A text with one half of a surrogate pair (`"\ud83d"`) is an error here. Version 1 put U+FFFD in its place.
//! In a configured field it is no error: that field is blank.

use std::collections::BTreeMap;

use serde::Deserialize;
use serde::de::DeserializeOwned;
use serde_json::value::RawValue;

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
#[serde(try_from = "BTreeMap<String, Box<RawValue>>")]
struct Fields {
    /// The title.
    summary: Option<String>,
    /// The workflow status.
    status: Option<Status>,
    /// When the ticket was created, such as `2026-01-15T10:30:00.000+0200`.
    created: Option<String>,
    /// The project of the ticket.
    project: Option<Project>,
    /// Every field by its ID, as Jira sent it. So a strange value in a configured field cannot make the answer fail.
    raw: BTreeMap<String, Box<RawValue>>,
}

impl TryFrom<BTreeMap<String, Box<RawValue>>> for Fields {
    type Error = String;

    fn try_from(raw: BTreeMap<String, Box<RawValue>>) -> Result<Self, Self::Error> {
        Ok(Self {
            summary: parse(&raw, "summary")?,
            status: parse(&raw, "status")?,
            created: parse(&raw, "created")?,
            project: parse(&raw, "project")?,
            raw,
        })
    }
}

/// Reads the field `id`, which can be missing or `null`. The error names the field.
fn parse<T: DeserializeOwned>(raw: &BTreeMap<String, Box<RawValue>>, id: &str) -> Result<Option<T>, String> {
    let Some(value) = raw.get(id) else {
        return Ok(None);
    };
    serde_json::from_str(value.get()).map_err(|error| {
        let error = error.to_string();
        // This position is inside the value. serde_json adds the one in the whole answer.
        let reason = error.rsplit_once(" at line ").map_or(&*error, |(reason, _)| reason);
        format!("the field {id}: {reason}")
    })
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

impl Issue {
    /// Returns the value of the field `id` as Jira sent it.
    pub(super) fn field(&self, id: &str) -> Option<&RawValue> {
        self.fields.as_ref()?.raw.get(id).map(Box::as_ref)
    }

    /// Makes the ticket of the domain, with the values of the configured fields.
    pub(super) fn into_domain(self, configured: BTreeMap<String, String>) -> issue::Issue {
        let fields = self.fields.unwrap_or_default();
        let project = fields.project.unwrap_or_default();
        issue::Issue {
            key: self.key,
            title: fields.summary.unwrap_or_default(),
            status: fields.status.and_then(|status| status.name).unwrap_or_default(),
            project: project.key.unwrap_or_default(),
            project_name: project.name.unwrap_or_default(),
            // A date that cannot be read must not stop the run: the ticket comes last.
            created: fields.created.as_deref().and_then(Timestamp::parse),
            fields: configured,
        }
    }
}

/// One entry in the list of all fields of the site.
#[derive(Debug, Deserialize)]
pub(super) struct Field {
    /// The ID, such as `customfield_10002` or `labels`. An entry without one is of no use.
    pub(super) id: Option<String>,
    /// The name that people see. More than one field can have it.
    pub(super) name: Option<String>,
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
