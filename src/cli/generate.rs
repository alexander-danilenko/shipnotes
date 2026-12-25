//! Generates the release notes: the command without a name.

use std::collections::BTreeSet;

use super::args::{Format, RunOptions};
use super::{Console, Error, Outcome, clock, inputs, on_own_thread, output, tickets};
use crate::config::{FailCheck, Override, Preprocessor};
use crate::git::{GithubIndex, Repository};
use crate::notes::model::{GateCheck, GateFailure, ReleaseNotes};
use crate::notes::{self, GithubCandidates, Linker, Settings};
use crate::render;

#[cfg(test)]
mod tests;

/// Reads the config, git and Jira, writes the notes, and then reports the release gate.
pub(super) async fn run(
    options: RunOptions,
    overrides: &[Override],
    console: &mut Console<'_>,
) -> Result<Outcome, Error> {
    let environment = inputs::environment();
    let dir = inputs::repository_dir(options.repo_dir(), &environment)?;
    console.header();
    let config = inputs::load_config(&dir, &environment, overrides, console)?;

    let repository = Repository::new(&dir);
    let needs_github = config.preprocessors.contains(&Preprocessor::GithubMarkdownLinks);
    let settings = Settings {
        generated_at: clock::now(),
        repository_url: inputs::repository_url(&repository, &config.github, needs_github, console).await?,
        run: inputs::run_record(&repository, &config, options.reference(), console).await?,
        groups: config.groups.into_iter().map(|group| group.name).collect(),
        rules: config.routing,
        fail_on: config.fail_on.into_iter().map(gate_check).collect(),
    };
    let run = &settings.run;
    let commits = repository
        .log(&run.range_start.hash, Some(&run.shipped_ref.r#ref))
        .await?;
    let jira = tickets::load(&config.jira, &commits, console).await?;
    let mut notes = notes::build(&commits, &settings, jira.as_ref());
    preprocess(&mut notes, &config.preprocessors, repository).await?;

    let output_file = options.output();
    // A template can loop for a long time.
    let render = move || {
        let schema_url = schema_url(env!("CARGO_PKG_VERSION"));
        let text = match options.format {
            Format::Markdown => render::markdown::render(&config.markdown.template, &notes, &schema_url)?,
            Format::Json => render::json::render(&notes, &schema_url)?,
        };
        Ok::<_, Error>((notes, text))
    };
    let (notes, text) = on_own_thread(render).await??;
    let written_to = output::write(&dir, output_file, text).await?;
    console.success(&format!("\n✨ Generated release notes for {} commits", commits.len()));
    console.note(&format!("📄 Written to: {written_to}"));
    Ok(report_gate(&notes, console))
}

/// Runs the preprocessors on the finished notes. The config turns them on, but their order is fixed.
async fn preprocess(
    notes: &mut ReleaseNotes,
    preprocessors: &[Preprocessor],
    repository: Repository,
) -> Result<(), Error> {
    if preprocessors.is_empty() {
        return Ok(());
    }
    let linker = Linker::new()?;
    if preprocessors.contains(&Preprocessor::GithubMarkdownLinks) {
        link_github(notes, &linker, repository).await?;
    }
    if preprocessors.contains(&Preprocessor::JiraMarkdownLinks) {
        linker.link_tickets(notes)?;
    }
    Ok(())
}

/// Links the pull requests and commits in the notes that exist on GitHub. Without any to look up, git does not run.
async fn link_github(notes: &mut ReleaseNotes, linker: &Linker, repository: Repository) -> Result<(), Error> {
    let candidates = linker.github_candidates(notes);
    if candidates == GithubCandidates::default() {
        return Ok(());
    }
    let index = GithubIndex::new(repository, &notes.repository_url).await;
    // This uses the network.
    let pull_requests = if candidates.pull_requests.is_empty() {
        BTreeSet::new()
    } else {
        index.pull_requests().await?
    };
    let hashes: Vec<&str> = candidates.hashes.into_iter().collect();
    let commits = index.commits(&hashes).await;
    linker.link_github(notes, &pull_requests, &commits);
    Ok(())
}

/// Returns the check of the notes for a check of the config.
fn gate_check(check: FailCheck) -> GateCheck {
    match check {
        FailCheck::MissingTickets => GateCheck::MissingTickets,
        FailCheck::Ungrouped => GateCheck::Ungrouped,
    }
}

/// Returns the URL of the JSON Schema for the output of `version`.
pub(super) fn schema_url(version: &str) -> String {
    let git_ref = git_ref(version);
    format!(
        "https://raw.githubusercontent.com/alexander-danilenko/shipnotes/{git_ref}/schema/shipnotes-output.schema.json"
    )
}

/// Returns the git ref with the files of `version`: its tag, or the main branch for a development version, which has no
/// tag.
pub(super) fn git_ref(version: &str) -> String {
    if version.ends_with("-dev") {
        "master".to_owned()
    } else {
        format!("v{version}")
    }
}

/// Lists the gate failures of the written notes.
fn report_gate(notes: &ReleaseNotes, console: &mut Console<'_>) -> Outcome {
    if notes.gate_failures.is_empty() {
        return Outcome::Success;
    }
    let lines: Vec<String> = notes
        .gate_failures
        .iter()
        .map(|failure| format!("\n   {}", describe(notes, failure)))
        .collect();
    console.failure(&format!("\n🚫 Release gate failed ({}){}", lines.len(), lines.concat()));
    Outcome::GateFailed
}

/// Describes a gate failure with the commit or the ticket that caused it.
fn describe(notes: &ReleaseNotes, failure: &GateFailure) -> String {
    let commit = notes.commits.get(&failure.commit);
    let ticket = notes.tickets.get(&failure.ticket);
    let cause = commit
        .map(|commit| format!("{} {}", commit.short_hash, commit.topic))
        .or_else(|| ticket.map(|ticket| format!("{} {}", ticket.key, ticket.title)));
    format!("{}: {}", failure.reason, cause.unwrap_or_default())
}
