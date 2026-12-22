//! Loads the Jira tickets of a run, and warns when Jira returned less than the run asked for.

use std::collections::BTreeSet;

use super::{Console, Error};
use crate::commit::Commit;
use crate::jira::Client;
use crate::notes::{self, ProjectName, TicketPatterns};
use crate::{config, issue::Issue};

#[cfg(test)]
mod tests;

/// Loads the tickets that `commits` carry and those that `jira.filter.jql` returns. It returns `None` when Jira is off,
/// and sends nothing when there is nothing to ask.
pub(super) async fn load(
    config: &config::Jira,
    commits: &[Commit],
    console: &mut Console<'_>,
) -> Result<Option<notes::Jira>, Error> {
    // The last gate made sure that an enabled Jira has both.
    let (Some(connection), Some(subject)) = (config.connection(), &config.commit_subject_regex) else {
        return Ok(None);
    };
    let client = Client::new(connection)?;
    let patterns = TicketPatterns {
        subject: subject.clone(),
        body: config.commit_body_regex.clone(),
    };
    let mut asked = patterns.keys_of_all(commits);
    let query = config.filter_query();
    if !asked.is_empty() || query.is_some() {
        console.note(&format!("Loading tickets from {}", client.site()));
    }

    let search = async {
        match query {
            Some(query) => client.search_keys(query).await.map(Some),
            None => Ok(None),
        }
    };
    // `generate` refuses `jira.fields` until this call can load them.
    let (loaded, filter_keys) = tokio::try_join!(client.load(&asked, &[]), search)?;
    let mut issues = loaded.issues;
    let not_carried: BTreeSet<String> = filter_keys.iter().flatten().cloned().collect();
    let not_carried = &not_carried - &asked;
    issues.extend(client.load(&not_carried, &[]).await?.issues);
    asked.extend(not_carried);

    if filter_keys.as_ref().is_some_and(BTreeSet::is_empty) {
        console.warn(
            "jira.filter.jql matched no tickets, so no ticket counts as part of the release: each one has \
            match_filter = false.",
        );
    }
    report_missing(&asked, &issues, console);
    Ok(Some(notes::Jira {
        patterns,
        projects: config
            .projects
            .iter()
            .map(|project| ProjectName {
                key: project.key.clone(),
                name: project.name.clone(),
            })
            .collect(),
        fields: Vec::new(),
        site: client.site().clone(),
        issues,
        filter_keys,
    }))
}

/// Warns about the `asked` keys that are not in `issues`. Jira gives no error for a ticket that the account cannot see,
/// so wrong credentials look like tickets that do not exist.
fn report_missing(asked: &BTreeSet<String>, issues: &[Issue], console: &mut Console<'_>) {
    let missing: Vec<&str> = asked
        .iter()
        .map(String::as_str)
        .filter(|key| issues.iter().all(|issue| issue.key != *key))
        .collect();
    if missing.is_empty() {
        return;
    }
    let keys = missing.join(", ");
    if issues.is_empty() {
        console.warn(&format!(
            "Jira returned no tickets. Check that jira.email and jira.token belong together, and that this account \
            can see the tickets: {keys}"
        ));
    } else {
        console.warn(&format!(
            "Jira did not return these tickets, so they have no title and no status. They do not exist, have a new \
            key, or this account cannot see them: {keys}"
        ));
    }
}
