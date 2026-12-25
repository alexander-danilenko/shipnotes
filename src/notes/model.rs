//! The data of the release notes, as `--format=json` writes it.
//!
//! These types are the output contract. A Markdown template and `shipnotes render` read exactly this document, and the
//! JSON Schema in `schema/` is generated from it. So the doc comments here are public documentation: they name JSON
//! keys, not Rust items. The order of the fields is the order of the keys.
//!
//! Three rules keep the document easy to read for a template, which computes nothing:
//!
//! - Every map has an `*_order` list beside it, and items refer to each other by key.
//! - Every link is a complete URL on the object it belongs to.
//! - Every key is always present. An empty value is `""`, `[]` or `{}`, never `null`.
//!
//! `shipnotes render` accepts less: a missing key gives the empty value, because a user can edit the document with `jq`
//! and an older version can have fewer keys. So each struct has a `serde` default, and each enum has the value
//! `Unknown`. A normal run never writes that value, and the schema does not list it.

use std::collections::BTreeMap;

use schemars::JsonSchema;
use serde::{Deserialize, Serialize};

/// The release notes: every kept commit, its groups, tickets and projects, and a record of how the run decided.
#[derive(Clone, Debug, Default, PartialEq, Eq, Serialize, Deserialize, JsonSchema)]
#[serde(default, deny_unknown_fields)]
pub struct ReleaseNotes {
    /// When the notes were built, as an RFC 3339 time with its offset. `""` when unknown.
    #[schemars(example = "2026-12-08T10:30:00+02:00")]
    pub generated_at: String,
    /// The web address of the GitHub repository. `""` when no repository resolved.
    #[schemars(example = "https://github.com/acme/widgets")]
    pub repository_url: String,
    /// The web address of the Jira site, without a path. `""` when Jira is off.
    #[schemars(example = "https://acme.atlassian.net")]
    pub jira_url: String,
    /// How the run chose its inputs: the range start and end, the shipped ref, the remote and the Jira filter query.
    pub run: Run,
    /// The commits in the notes, keyed by full hash. A commit that a rule's `skip` dropped is in `skipped_commits`
    /// instead, unless a `fail` action recorded a gate failure for it: that commit stays here.
    pub commits: BTreeMap<String, Commit>,
    /// Commit hashes, oldest first (the order of `git log --reverse`).
    pub commits_order: Vec<String>,
    /// The commits that a rule's `skip` action dropped from the notes, keyed by full hash. Their text is raw: the
    /// preprocessors do not run on them.
    pub skipped_commits: BTreeMap<String, SkippedCommit>,
    /// Skipped commit hashes, oldest first.
    pub skipped_commits_order: Vec<String>,
    /// The groups, keyed by name. A group with no commits is left out.
    pub groups: BTreeMap<String, Group>,
    /// Group names: first in config order, then the groups that are not in the config, alphabetically.
    pub groups_order: Vec<String>,
    /// Hashes of the commits that no routing rule put in a group, oldest first.
    pub ungrouped: Vec<String>,
    /// Every configured routing rule, keyed by its `id`, with the commits it matched. A rule that matched nothing has
    /// empty `commits` and `skipped_commits`.
    pub rules: BTreeMap<String, Rule>,
    /// Rule ids in config order.
    pub rules_order: Vec<String>,
    /// The Jira projects of the tickets in the notes, keyed by project key. `{}` when Jira is off.
    pub projects: BTreeMap<String, Project>,
    /// Project keys: first in `jira.projects` order, then the rest alphabetically.
    pub projects_order: Vec<String>,
    /// The tickets that the commits carry and the missing tickets, keyed by ticket key. `{}` when Jira is off.
    pub tickets: BTreeMap<String, Ticket>,
    /// Ticket keys, oldest first by `created_at`. Tickets with an unknown date come last.
    pub tickets_order: Vec<String>,
    /// Aliases of the `jira.fields` entries, in config order: the keys of the `fields` of every ticket. `[]` when none
    /// are configured or Jira is off.
    pub ticket_fields_order: Vec<String>,
    /// Keys of the tickets that the `jira.filter.jql` query returned and no commit in the range carries, oldest first.
    /// Each is in `tickets` with `missing_in_range` true. `[]` without a filter.
    pub missing_tickets: Vec<String>,
    /// Why the release gate failed. First the `fail` actions of the routing rules, commit by commit, oldest first. Then
    /// the ungrouped commits and the missing tickets, when `fail_on` lists them. `[]` when the gate passes. With any
    /// entry, shipnotes still writes the notes and exits with code 2.
    pub gate_failures: Vec<GateFailure>,
}

/// How the run chose its inputs, so that a wrong range or shipped ref is visible in the notes.
#[derive(Clone, Debug, Default, PartialEq, Eq, Serialize, Deserialize, JsonSchema)]
#[serde(default, deny_unknown_fields)]
pub struct Run {
    /// The commit that the range starts after.
    pub range_start: RangeStart,
    /// The last commit of the range.
    pub range_end: RangeEnd,
    /// The branch or tag scanned for work that is already released.
    pub shipped_ref: ShippedRef,
    /// The configured `git.remote`. `""` when it is unset, which means the first remote, and when it is not a plain
    /// remote name, because a URL could carry a password.
    #[schemars(example = &"origin")]
    pub remote: String,
    /// The `jira.filter.jql` query of the run. `""` when Jira is off or no query is set.
    #[schemars(example = "fixVersion = 1.2.0")]
    pub jira_filter_jql: String,
    /// The Jira page that lists the tickets of `jira_filter_jql`. `""` when Jira is off or no query is set.
    #[schemars(example = "https://acme.atlassian.net/issues/?jql=fixVersion+%3D+1.2.0")]
    pub jira_filter_url: String,
}

/// The commit that the range starts after (exclusive).
#[derive(Clone, Debug, Default, PartialEq, Eq, Serialize, Deserialize, JsonSchema)]
#[serde(default, deny_unknown_fields)]
pub struct RangeStart {
    /// The range start as given: the argument, `git.last_ref`, or the name of the newest release tag.
    #[schemars(example = "v1.2.0")]
    pub r#ref: String,
    /// Full hash of the commit that `ref` points at. `""` when it does not resolve.
    pub hash: String,
    /// Where the range start came from.
    pub source: RangeStartSource,
}

/// Where the range start came from.
#[derive(Clone, Copy, Debug, Default, PartialEq, Eq, Serialize, Deserialize, JsonSchema)]
#[serde(rename_all = "snake_case")]
pub enum RangeStartSource {
    /// A saved document does not say it.
    #[default]
    #[serde(rename = "")]
    #[schemars(skip)]
    Unknown,
    /// The `<ref>` argument on the command line.
    Argument,
    /// The `git.last_ref` config key.
    LastRef,
    /// The newest tag on the remote that `HEAD` contains.
    NewestTag,
}

/// The last commit of the range: the current checkout.
#[derive(Clone, Debug, Default, PartialEq, Eq, Serialize, Deserialize, JsonSchema)]
#[serde(default, deny_unknown_fields)]
pub struct RangeEnd {
    /// Always `HEAD`.
    #[schemars(example = &"HEAD")]
    pub r#ref: String,
    /// Full hash of `HEAD`. `""` when it does not resolve.
    pub hash: String,
}

/// The branch or tag scanned for work that is already released.
#[derive(Clone, Debug, Default, PartialEq, Eq, Serialize, Deserialize, JsonSchema)]
#[serde(default, deny_unknown_fields)]
pub struct ShippedRef {
    /// The scanned branch or tag. `""` when none resolved.
    #[schemars(example = "origin/main")]
    pub r#ref: String,
    /// Where the shipped ref came from.
    pub source: ShippedRefSource,
}

/// Where the shipped ref came from.
#[derive(Clone, Copy, Debug, Default, PartialEq, Eq, Serialize, Deserialize, JsonSchema)]
#[serde(rename_all = "snake_case")]
pub enum ShippedRefSource {
    /// A saved document does not say it.
    #[default]
    #[serde(rename = "")]
    #[schemars(skip)]
    Unknown,
    /// The `git.shipped_ref` config key.
    Config,
    /// The default branch of the repository, found through the git remote.
    DefaultBranch,
    /// No shipped ref resolved, so the scan of the shipped ref is off.
    None,
}

/// A commit in the notes.
#[derive(Clone, Debug, Default, PartialEq, Eq, Serialize, Deserialize, JsonSchema)]
#[serde(default, deny_unknown_fields)]
pub struct Commit {
    /// Full 40-character hash.
    pub hash: String,
    /// 7-character hash.
    pub short_hash: String,
    /// The GitHub page of the commit. `""` when no repository resolved.
    #[schemars(example = "https://github.com/acme/widgets/commit/0123456789abcdef0123456789abcdef01234567")]
    pub url: String,
    /// First line of the commit message. With the `github_markdown_links` or `jira_markdown_links` preprocessor on, the
    /// references they cover are Markdown links.
    #[schemars(example = "FE-123: fix login redirect")]
    pub topic: String,
    /// Full commit message, topic included. With the `github_markdown_links` or `jira_markdown_links` preprocessor on,
    /// the references they cover are Markdown links.
    pub body: String,
    /// The commit author, then any co-authors.
    pub authors: Vec<String>,
    /// The groups that the commit joined, in the order in which the routing rules added them. `[]` when no rule grouped
    /// it.
    pub groups: Vec<String>,
    /// The tags that the `tag` actions of the routing rules added, in rule order, each once. `[]` when no rule tagged
    /// it.
    #[schemars(extend("examples" = [["breaking", "ui"]]))]
    pub tags: Vec<String>,
    /// Keys of every ticket that the commit carries, inside the Jira filter or not. The `match_filter` of each ticket
    /// tells which.
    pub tickets: Vec<String>,
    /// The pull requests that the topic refers to as `(#123)`, in the order in which they appear.
    pub pull_requests: Vec<PullRequest>,
    /// The routing rules that matched the commit, in rule order. `[]` when no rule matched.
    pub routed_by: Vec<RoutingStep>,
    /// `true` when `shipped_evidence` is not empty: the change of the commit has already gone out.
    pub already_shipped: bool,
    /// Why the commit counts as already shipped. `[]` when nothing says so.
    pub shipped_evidence: Vec<ShippedEvidence>,
}

/// A commit that the `skip` action of a routing rule dropped from the notes. It is in no group and carries no tickets.
#[derive(Clone, Debug, Default, PartialEq, Eq, Serialize, Deserialize, JsonSchema)]
#[serde(default, deny_unknown_fields)]
pub struct SkippedCommit {
    /// Full 40-character hash.
    pub hash: String,
    /// 7-character hash.
    pub short_hash: String,
    /// The GitHub page of the commit. `""` when no repository resolved.
    pub url: String,
    /// First line of the commit message, raw.
    pub topic: String,
    /// Full commit message, topic included, raw.
    pub body: String,
    /// The commit author, then any co-authors.
    pub authors: Vec<String>,
    /// The routing rules that matched the commit, in rule order. The `skip` of the last one dropped it.
    pub routed_by: Vec<RoutingStep>,
    /// `true` when `shipped_evidence` is not empty.
    pub already_shipped: bool,
    /// Why the commit counts as already shipped. `[]` when nothing says so.
    pub shipped_evidence: Vec<ShippedEvidence>,
}

/// A pull request that the topic of a commit refers to.
#[derive(Clone, Debug, Default, PartialEq, Eq, Serialize, Deserialize, JsonSchema)]
#[serde(default, deny_unknown_fields)]
pub struct PullRequest {
    /// Pull request number.
    #[schemars(example = 42)]
    pub number: u64,
    /// The GitHub page of the pull request. `""` when no repository resolved.
    #[schemars(example = "https://github.com/acme/widgets/pull/42")]
    pub url: String,
}

/// What one matching routing rule did to a commit.
#[derive(Clone, Debug, Default, PartialEq, Eq, Serialize, Deserialize, JsonSchema)]
#[serde(default, deny_unknown_fields)]
pub struct RoutingStep {
    /// The `id` of the matching rule, a key of `rules`.
    #[schemars(example = "routing[3]", example = &"skip_merges")]
    pub rule: String,
    /// The groups that this rule newly added, in order. A group that an earlier rule already added is not listed.
    pub added_groups: Vec<String>,
    /// The tags that this rule newly added, in order. A tag that an earlier rule already added is not listed.
    pub added_tags: Vec<String>,
    /// The gate failure reasons that this rule newly recorded, in order. A reason that an earlier rule already recorded
    /// is not listed.
    pub added_failures: Vec<String>,
    /// `true` when the `break` or `skip` of this rule ended the evaluation of the commit.
    pub stopped: bool,
}

/// One reason why a commit counts as already shipped. It describes the other commit in full, because that commit can be
/// outside the range.
#[derive(Clone, Debug, Default, PartialEq, Eq, Serialize, Deserialize, JsonSchema)]
#[serde(default, deny_unknown_fields)]
pub struct ShippedEvidence {
    /// How git showed it.
    pub method: EvidenceMethod,
    /// Full hash of the other commit: the copy on the shipped ref, or the paired commit in the range.
    pub hash: String,
    /// 7-character hash of the other commit.
    pub short_hash: String,
    /// The GitHub page of the other commit. `""` when no repository resolved.
    pub url: String,
    /// Where the other commit is.
    pub location: EvidenceLocation,
    /// The shipped ref for `shipped_ref_trailer` evidence. `""` for the other methods.
    #[schemars(example = "origin/main")]
    pub r#ref: String,
}

/// How git showed that the change of a commit has already gone out.
#[derive(Clone, Copy, Debug, Default, PartialEq, Eq, Serialize, Deserialize, JsonSchema)]
#[serde(rename_all = "snake_case")]
pub enum EvidenceMethod {
    /// A saved document does not say it.
    #[default]
    #[serde(rename = "")]
    #[schemars(skip)]
    Unknown,
    /// A commit on the shipped ref says that it cherry-picked this one.
    ShippedRefTrailer,
    /// A `cherry-pick -x` trailer links this commit and another one in the range, in either direction.
    XTrailer,
    /// Another commit in the range carries the identical change (the same `git patch-id`).
    PatchId,
}

/// Where to find the commit that a piece of shipped evidence names.
#[derive(Clone, Copy, Debug, Default, PartialEq, Eq, Serialize, Deserialize, JsonSchema)]
#[serde(rename_all = "snake_case")]
pub enum EvidenceLocation {
    /// A saved document does not say it.
    #[default]
    #[serde(rename = "")]
    #[schemars(skip)]
    Unknown,
    /// It is a key of `commits`.
    Commits,
    /// It is a key of `skipped_commits`.
    SkippedCommits,
    /// It is outside the range, on the shipped ref.
    ShippedRef,
}

/// A group of commits, with the tickets that those commits carry. A ticket whose commits are in several groups is in
/// each of them, with only the commits of that group.
#[derive(Clone, Debug, Default, PartialEq, Eq, Serialize, Deserialize, JsonSchema)]
#[serde(default, deny_unknown_fields)]
pub struct Group {
    /// Hashes of the commits of the group, oldest first.
    pub commits: Vec<String>,
    /// For each ticket key, the hashes of the commits of this group that carry it, oldest first.
    pub tickets: BTreeMap<String, Vec<String>>,
    /// The ticket keys of the group, oldest ticket first.
    pub tickets_order: Vec<String>,
}

/// A configured routing rule and the commits it matched.
#[derive(Clone, Debug, Default, PartialEq, Eq, Serialize, Deserialize, JsonSchema)]
#[serde(default, deny_unknown_fields)]
pub struct Rule {
    /// The name of the rule when it has one, else `routing[<index>]`.
    #[schemars(example = &"skip_merges", example = "routing[2]")]
    pub id: String,
    /// The configured name of the rule. `""` when it has none.
    pub name: String,
    /// The place of the rule in the `routing` list of the config. The first rule has 0.
    pub index: usize,
    /// The actions of the rule, in order.
    pub actions: Vec<RuleAction>,
    /// Hashes of the kept commits that the rule matched, oldest first. Each is a key of `commits`.
    pub commits: Vec<String>,
    /// Hashes of the skipped commits that the rule matched, oldest first. Each is a key of `skipped_commits`.
    pub skipped_commits: Vec<String>,
}

/// One action of a routing rule.
#[derive(Clone, Debug, Default, PartialEq, Eq, Serialize, Deserialize, JsonSchema)]
#[serde(default, deny_unknown_fields)]
pub struct RuleAction {
    /// What the action does.
    pub kind: RuleActionKind,
    /// The group that `add_group` adds the commit to. `""` for the other kinds.
    pub group: String,
    /// The tag that `tag` adds to the commit. `""` for the other kinds.
    pub tag: String,
    /// The gate failure reason that `fail` records. `""` for the other kinds.
    pub reason: String,
}

/// What an action of a routing rule does.
#[derive(Clone, Copy, Debug, Default, PartialEq, Eq, Serialize, Deserialize, JsonSchema)]
#[serde(rename_all = "snake_case")]
pub enum RuleActionKind {
    /// A saved document does not say it.
    #[default]
    #[serde(rename = "")]
    #[schemars(skip)]
    Unknown,
    /// Adds the commit to a group.
    AddGroup,
    /// Drops the commit from the notes, and ends the evaluation of the rules for it.
    Skip,
    /// Ends the evaluation of the rules for the commit.
    Break,
    /// Adds a tag to the commit.
    Tag,
    /// Records a gate failure for the commit.
    Fail,
}

/// A Jira project that has tickets in the notes.
#[derive(Clone, Debug, Default, PartialEq, Eq, Serialize, Deserialize, JsonSchema)]
#[serde(default, deny_unknown_fields)]
pub struct Project {
    /// Project key.
    #[schemars(example = &"PROJ")]
    pub key: String,
    /// The name from `jira.projects`, else the name that Jira returns.
    pub title: String,
    /// The ticket keys of the project, oldest ticket first.
    pub tickets: Vec<String>,
}

/// A Jira ticket. The title, the status and the creation time are empty when Jira did not return it: the key has a
/// typo, or the account cannot see the ticket.
#[derive(Clone, Debug, Default, PartialEq, Eq, Serialize, Deserialize, JsonSchema)]
#[serde(default, deny_unknown_fields)]
pub struct Ticket {
    /// Ticket key.
    #[schemars(example = "PROJ-123")]
    pub key: String,
    /// Project key, a key of `projects`.
    #[schemars(example = &"PROJ")]
    pub project: String,
    /// Ticket summary from Jira. `""` when Jira did not return the ticket.
    pub title: String,
    /// Status label from Jira. `""` when Jira did not return the ticket.
    #[schemars(example = "In Progress")]
    pub status: String,
    /// When the ticket was created, as an RFC 3339 time with its offset. `""` when unknown.
    #[schemars(example = "2026-12-07T10:04:46Z")]
    pub created_at: String,
    /// The Jira page of the ticket. `""` when the Jira site is unknown.
    #[schemars(example = "https://acme.atlassian.net/browse/PROJ-123")]
    pub url: String,
    /// `true` when `jira.filter.jql` returned the ticket or no filter is set, `false` for a ticket outside the result.
    /// The commits of a ticket with `false` match the routing condition `ticket_filter_match: false`.
    pub match_filter: bool,
    /// `true` for a ticket that `jira.filter.jql` returned and no commit in the range carries. Its key is in
    /// `missing_tickets`, and it has no commits.
    pub missing_in_range: bool,
    /// Hashes of the commits of the ticket, oldest first. `[]` for a missing ticket.
    pub commits: Vec<String>,
    /// The tags of the commits of the ticket, each once, in the order in which its commits (oldest first) first carry
    /// them. `[]` when none of its commits has a tag.
    pub tags: Vec<String>,
    /// The `jira.fields` values, keyed by alias. Each is one readable string: an object shows its `displayName`,
    /// `name`, `value` or `key`, a list joins its items with `, `, and a boolean is `true` or `false`. Every alias in
    /// `ticket_fields_order` is present, with `""` when the field is empty, could not be read, or Jira did not return
    /// the ticket. `{}` when no fields are configured.
    #[schemars(extend("examples" = [{"flagged": "Impediment", "fix_versions": "1.2.0, 1.3.0"}]))]
    pub fields: BTreeMap<String, String>,
}

/// One reason why the release gate failed.
#[derive(Clone, Debug, Default, PartialEq, Eq, Serialize, Deserialize, JsonSchema)]
#[serde(default, deny_unknown_fields)]
pub struct GateFailure {
    /// What found the failure.
    pub check: GateCheck,
    /// Why the gate failed, in words: the reason of the `fail` action, or a fixed sentence for a `fail_on` check.
    pub reason: String,
    /// Hash of the failing commit, a key of `commits`. `""` for a missing ticket.
    pub commit: String,
    /// Key of the missing ticket, a key of `tickets`. `""` for the failure of a commit.
    pub ticket: String,
}

/// The check behind a gate failure.
#[derive(Clone, Copy, Debug, Default, PartialEq, Eq, Serialize, Deserialize, JsonSchema)]
#[serde(rename_all = "snake_case")]
pub enum GateCheck {
    /// A saved document does not say it.
    #[default]
    #[serde(rename = "")]
    #[schemars(skip)]
    Unknown,
    /// The `fail` action of a routing rule matched the commit.
    Rule,
    /// `fail_on` lists `missing_tickets`, and the Jira filter returned a ticket that no commit in the range carries.
    MissingTickets,
    /// `fail_on` lists `ungrouped`, and no routing rule put the commit in a group.
    Ungrouped,
}
