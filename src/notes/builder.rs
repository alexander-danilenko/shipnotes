//! Builds the release notes from the commits of the range, the settings and the loaded tickets.

use std::collections::{BTreeMap, BTreeSet};

use super::links::{commit_url, pull_requests};
use super::model::{
    self, EvidenceLocation, EvidenceMethod, GateCheck, GateFailure, Group, Project, ReleaseNotes, RoutingStep,
    RuleAction, RuleActionKind, Run, ShippedEvidence, SkippedCommit,
};
use super::tickets::{Jira, ResolvedTicket};
use crate::commit::{self, Commit, short_hash};
use crate::routing::{self, Action, Outcome, Rule, Step, classify};

#[cfg(test)]
pub(super) mod tests;

/// How to build the notes, apart from Jira.
#[derive(Debug, Clone)]
pub struct Settings {
    /// When the run started, as an RFC 3339 time.
    pub generated_at: String,
    /// The web page of the GitHub repository, without a slash at the end. Without it, the GitHub links are empty.
    pub repository_url: Option<String>,
    /// How the run chose its inputs. The notes show it as it is, except that [`build()`] sets `jira_filter_url`.
    pub run: Run,
    /// The names of the configured groups, in the order of the output.
    pub groups: Vec<String>,
    /// The routing rules, in the order in which they run. Each has its own id.
    pub rules: Vec<Rule>,
    /// The checks of the whole run that can fail the release gate. The `fail` actions of the rules always can.
    pub fail_on: Vec<GateCheck>,
}

/// Builds the notes from `commits`, oldest first. Without `jira`, no commit carries a ticket.
///
/// The `topic` and `body` of a commit in the result are raw. A [`Linker`](super::Linker) can then change
/// references in these two texts into links. At that point the rules have already seen the raw text, only the kept
/// commits are left to look up on GitHub, and each ticket has its URL.
#[must_use]
pub fn build(commits: &[Commit], settings: &Settings, jira: Option<&Jira>) -> ReleaseNotes {
    let carried: Vec<Vec<String>> = commits
        .iter()
        .map(|commit| jira.map_or_else(Vec::new, |jira| jira.patterns.keys(commit)))
        .collect();
    let in_range: BTreeSet<&str> = carried.iter().flatten().map(String::as_str).collect();
    let tickets = jira.map_or_else(Vec::new, |jira| jira.resolve(&in_range));
    let by_key: BTreeMap<&str, &ResolvedTicket> = tickets
        .iter()
        .map(|resolved| (resolved.ticket.key.as_str(), resolved))
        .collect();

    // Shipped evidence can name any commit of the range, so all of them are routed before the first one is added.
    let routed: Vec<RoutedCommit<'_>> = commits
        .iter()
        .zip(&carried)
        .map(|(commit, keys)| {
            let tickets = keys
                .iter()
                .filter_map(|key| by_key.get(key.as_str()).copied())
                .collect();
            RoutedCommit::new(commit, tickets, &settings.rules)
        })
        .collect();
    let locations = routed
        .iter()
        .map(|routed| (routed.commit.hash.as_str(), routed.location()))
        .collect();

    let mut builder = Builder {
        repository_url: settings.repository_url.as_deref(),
        locations,
        notes: empty_notes(settings, jira),
    };
    for commit in &routed {
        if commit.is_skipped() {
            builder.add_skipped_commit(commit);
        } else {
            builder.add_commit(commit);
        }
    }
    builder.add_tickets_and_projects(&tickets);

    let mut notes = builder.notes;
    notes.groups_order = declared_first(&settings.groups, &notes.groups);
    if let Some(jira) = jira {
        notes.projects_order = declared_first(jira.projects.iter().map(|project| &project.key), &notes.projects);
    }
    add_run_wide_failures(&mut notes, &settings.fail_on);
    notes
}

/// A commit with its tickets and the decisions of the rules.
struct RoutedCommit<'a> {
    /// The commit.
    commit: &'a Commit,
    /// The tickets it carries.
    tickets: Vec<&'a ResolvedTicket>,
    /// What the rules decided.
    outcome: Outcome<'a>,
}

impl<'a> RoutedCommit<'a> {
    /// Runs the rules over `commit`.
    fn new(commit: &'a Commit, tickets: Vec<&'a ResolvedTicket>, rules: &'a [Rule]) -> Self {
        let visible = routing::Commit {
            subject: &commit.topic,
            body: &commit.message,
            already_shipped: commit.is_already_shipped(),
            tickets: tickets.iter().map(|ticket| ticket.for_routing()).collect(),
        };
        Self {
            commit,
            tickets,
            outcome: classify(rules, &visible),
        }
    }

    /// Tells whether the commit is left out of the notes. A gate failure keeps a skipped commit in them, so that the
    /// commit that blocks a release is never hidden.
    fn is_skipped(&self) -> bool {
        self.outcome.skipped && self.outcome.failures.is_empty()
    }

    /// Tells which map of the notes holds the commit.
    fn location(&self) -> EvidenceLocation {
        if self.is_skipped() {
            EvidenceLocation::SkippedCommits
        } else {
            EvidenceLocation::Commits
        }
    }
}

/// The notes while the commits are added to them.
struct Builder<'a> {
    /// The web page of the GitHub repository.
    repository_url: Option<&'a str>,
    /// The place in the notes of every commit of the range, by hash.
    locations: BTreeMap<&'a str, EvidenceLocation>,
    /// The notes so far.
    notes: ReleaseNotes,
}

impl Builder<'_> {
    /// Adds a kept commit, also to its groups, rules and tickets.
    fn add_commit(&mut self, routed: &RoutedCommit<'_>) {
        let RoutedCommit {
            commit,
            tickets,
            outcome,
        } = routed;
        let hash = &commit.hash;
        let keys: Vec<&String> = tickets.iter().map(|resolved| &resolved.ticket.key).collect();

        for &name in &outcome.groups {
            let group = self.notes.groups.entry(name.to_owned()).or_insert_with(|| Group {
                commits: Vec::new(),
                tickets: BTreeMap::new(),
                tickets_order: Vec::new(),
            });
            group.commits.push(hash.clone());
            for &key in &keys {
                group.tickets.entry(key.clone()).or_default().push(hash.clone());
            }
        }
        if outcome.groups.is_empty() {
            self.notes.ungrouped.push(hash.clone());
        }
        for resolved in tickets {
            let ticket = self
                .notes
                .tickets
                .entry(resolved.ticket.key.clone())
                .or_insert_with(|| resolved.ticket.clone());
            ticket.commits.push(hash.clone());
            for &tag in &outcome.tags {
                if !ticket.tags.iter().any(|known| known == tag) {
                    ticket.tags.push(tag.to_owned());
                }
            }
        }
        for &reason in &outcome.failures {
            self.notes.gate_failures.push(GateFailure {
                check: GateCheck::Rule,
                reason: reason.to_owned(),
                commit: hash.clone(),
                ticket: String::new(),
            });
        }

        let added = model::Commit {
            hash: hash.clone(),
            short_hash: short_hash(hash).to_owned(),
            url: commit_url(self.repository_url, hash),
            topic: commit.topic.clone(),
            body: commit.message.clone(),
            authors: commit.authors.clone(),
            groups: owned(&outcome.groups),
            tags: owned(&outcome.tags),
            tickets: keys.into_iter().cloned().collect(),
            pull_requests: pull_requests(self.repository_url, &commit.topic),
            routed_by: self.record_steps(&outcome.steps, |rule| rule.commits.push(hash.clone())),
            already_shipped: commit.is_already_shipped(),
            shipped_evidence: self.evidence(commit),
        };
        self.notes.commits.insert(hash.clone(), added);
        self.notes.commits_order.push(hash.clone());
    }

    /// Adds a commit that a rule skipped. It is in no group, and it adds no ticket to the notes.
    fn add_skipped_commit(&mut self, routed: &RoutedCommit<'_>) {
        let commit = routed.commit;
        let hash = &commit.hash;
        let added = SkippedCommit {
            hash: hash.clone(),
            short_hash: short_hash(hash).to_owned(),
            url: commit_url(self.repository_url, hash),
            topic: commit.topic.clone(),
            body: commit.message.clone(),
            authors: commit.authors.clone(),
            routed_by: self.record_steps(&routed.outcome.steps, |rule| rule.skipped_commits.push(hash.clone())),
            already_shipped: commit.is_already_shipped(),
            shipped_evidence: self.evidence(commit),
        };
        self.notes.skipped_commits.insert(hash.clone(), added);
        self.notes.skipped_commits_order.push(hash.clone());
    }

    /// Calls `record` on the rule of each step, and returns the steps for the commit.
    fn record_steps(&mut self, steps: &[Step<'_>], record: impl Fn(&mut model::Rule)) -> Vec<RoutingStep> {
        steps
            .iter()
            .map(|step| {
                if let Some(rule) = self.notes.rules.get_mut(step.rule_id) {
                    record(rule);
                }
                RoutingStep {
                    rule: step.rule_id.to_owned(),
                    added_groups: owned(&step.added_groups),
                    added_tags: owned(&step.added_tags),
                    added_failures: owned(&step.added_failures),
                    stopped: step.stopped,
                }
            })
            .collect()
    }

    /// Describes the commits that show that `commit` already shipped.
    fn evidence(&self, commit: &Commit) -> Vec<ShippedEvidence> {
        commit
            .shipped_evidence
            .iter()
            .map(|evidence| {
                let hash = evidence.hash.as_str();
                let (method, shipped_ref) = match &evidence.method {
                    commit::EvidenceMethod::ShippedRefTrailer { shipped_ref } => {
                        (EvidenceMethod::ShippedRefTrailer, shipped_ref.clone())
                    }
                    commit::EvidenceMethod::XTrailer => (EvidenceMethod::XTrailer, String::new()),
                    commit::EvidenceMethod::PatchId => (EvidenceMethod::PatchId, String::new()),
                };
                ShippedEvidence {
                    method,
                    hash: hash.to_owned(),
                    short_hash: short_hash(hash).to_owned(),
                    url: commit_url(self.repository_url, hash),
                    location: self
                        .locations
                        .get(hash)
                        .copied()
                        .unwrap_or(EvidenceLocation::ShippedRef),
                    r#ref: shipped_ref,
                }
            })
            .collect()
    }

    /// Adds the missing tickets, and puts all tickets in the order of `tickets`: in the notes, their groups and their
    /// projects. A ticket whose commits are all skipped is not in the notes, and it is not missing either.
    fn add_tickets_and_projects(&mut self, tickets: &[ResolvedTicket]) {
        let notes = &mut self.notes;
        for ResolvedTicket {
            ticket, project_name, ..
        } in tickets
        {
            let key = &ticket.key;
            if ticket.missing_in_range {
                notes.missing_tickets.push(key.clone());
                notes.tickets.insert(key.clone(), ticket.clone());
            }
            if !notes.tickets.contains_key(key) {
                continue;
            }
            notes.tickets_order.push(key.clone());
            for group in notes.groups.values_mut() {
                if group.tickets.contains_key(key) {
                    group.tickets_order.push(key.clone());
                }
            }
            // The first ticket names the project. Tickets that Jira did not return come last, and know only its key.
            let project = notes.projects.entry(ticket.project.clone()).or_insert_with(|| Project {
                key: ticket.project.clone(),
                title: project_name.clone(),
                tickets: Vec::new(),
            });
            project.tickets.push(key.clone());
        }
    }
}

/// Returns the notes of a range without commits.
fn empty_notes(settings: &Settings, jira: Option<&Jira>) -> ReleaseNotes {
    ReleaseNotes {
        generated_at: settings.generated_at.clone(),
        repository_url: settings.repository_url.clone().unwrap_or_default(),
        jira_url: jira.map_or_else(String::new, Jira::site_root),
        run: Run {
            jira_filter_url: jira.map_or_else(String::new, |jira| jira.filter_url(&settings.run.jira_filter_jql)),
            ..settings.run.clone()
        },
        commits: BTreeMap::new(),
        commits_order: Vec::new(),
        skipped_commits: BTreeMap::new(),
        skipped_commits_order: Vec::new(),
        groups: BTreeMap::new(),
        groups_order: Vec::new(),
        ungrouped: Vec::new(),
        rules: settings
            .rules
            .iter()
            .enumerate()
            .map(|(index, rule)| (rule.id.clone(), describe_rule(index, rule)))
            .collect(),
        rules_order: settings.rules.iter().map(|rule| rule.id.clone()).collect(),
        projects: BTreeMap::new(),
        projects_order: Vec::new(),
        tickets: BTreeMap::new(),
        tickets_order: Vec::new(),
        ticket_fields_order: jira.map_or_else(Vec::new, |jira| jira.fields.clone()),
        missing_tickets: Vec::new(),
        gate_failures: Vec::new(),
    }
}

/// Describes a configured rule that has matched no commit yet.
fn describe_rule(index: usize, rule: &Rule) -> model::Rule {
    let describe_action = |action: &Action| {
        let (kind, group, tag, reason) = match action {
            Action::AddGroup(group) => (RuleActionKind::AddGroup, group.as_str(), "", ""),
            Action::Tag(tag) => (RuleActionKind::Tag, "", tag.as_str(), ""),
            Action::Fail(reason) => (RuleActionKind::Fail, "", "", reason.as_str()),
            Action::Skip => (RuleActionKind::Skip, "", "", ""),
            Action::Break => (RuleActionKind::Break, "", "", ""),
        };
        RuleAction {
            kind,
            group: group.to_owned(),
            tag: tag.to_owned(),
            reason: reason.to_owned(),
        }
    };
    model::Rule {
        id: rule.id.clone(),
        name: rule.name.clone().unwrap_or_default(),
        index,
        actions: rule.actions.iter().map(describe_action).collect(),
        commits: Vec::new(),
        skipped_commits: Vec::new(),
    }
}

/// Adds the gate failures of the checks in `fail_on`, after those of the rules.
fn add_run_wide_failures(notes: &mut ReleaseNotes, fail_on: &[GateCheck]) {
    if fail_on.contains(&GateCheck::Ungrouped) {
        notes
            .gate_failures
            .extend(notes.ungrouped.iter().map(|hash| GateFailure {
                check: GateCheck::Ungrouped,
                reason: "commit is in no group".to_owned(),
                commit: hash.clone(),
                ticket: String::new(),
            }));
    }
    if fail_on.contains(&GateCheck::MissingTickets) {
        notes
            .gate_failures
            .extend(notes.missing_tickets.iter().map(|key| GateFailure {
                check: GateCheck::MissingTickets,
                reason: "ticket is in the Jira filter but no commit in the range carries it".to_owned(),
                commit: String::new(),
                ticket: key.clone(),
            }));
    }
}

/// Lists the keys of `present`: first those in `declared`, in that order, then the rest alphabetically.
fn declared_first<'a, V>(
    declared: impl IntoIterator<Item = &'a String>,
    present: &'a BTreeMap<String, V>,
) -> Vec<String> {
    let mut order = Vec::new();
    for name in declared.into_iter().chain(present.keys()) {
        if present.contains_key(name) && !order.contains(name) {
            order.push(name.clone());
        }
    }
    order
}

/// Copies borrowed texts into the notes.
fn owned(texts: &[&str]) -> Vec<String> {
    texts.iter().map(|&text| text.to_owned()).collect()
}
