use proptest::prelude::*;
use url::Url;

use super::*;
use crate::issue::{Issue, Timestamp};
use crate::notes::model::{RangeEnd, RangeStart, RangeStartSource, Rule as RuleRecord, ShippedRef, ShippedRefSource};
use crate::notes::{ProjectName, TicketPatterns};
use crate::routing::{Condition, Definition, ValueKind, parse_regex};

pub(in crate::notes) const REPOSITORY: &str = "https://github.com/acme/widgets";

/// A commit with a short fake hash. Its topic is the first line of `message`.
pub(in crate::notes) fn commit(hash: &str, message: &str) -> Commit {
    Commit {
        hash: hash.into(),
        authors: vec!["Jane".into()],
        topic: message.lines().next().unwrap_or_default().into(),
        message: message.into(),
        shipped_evidence: Vec::new(),
    }
}

/// A ticket of the project in its key, created on this day of January 2026 at 09:00 UTC.
pub(in crate::notes) fn issue(key: &str, status: &str, day: u32) -> Issue {
    Issue {
        key: key.into(),
        title: format!("{key} title"),
        status: status.into(),
        project: key.split('-').next().unwrap().into(),
        created: Timestamp::parse(&format!("2026-01-{day:02}T09:00:00Z")),
        ..Issue::default()
    }
}

/// Settings that find a key at the start of a subject, and these tickets as all that Jira knows.
pub(in crate::notes) fn jira<const N: usize>(issues: [Issue; N]) -> Jira {
    Jira {
        patterns: TicketPatterns {
            subject: parse_regex("/^[a-z]+-[0-9]+/i").unwrap(),
            body: None,
        },
        projects: Vec::new(),
        fields: Vec::new(),
        site: Url::parse("https://acme.atlassian.net/jira").unwrap(),
        issues: issues.into(),
        filter_keys: None,
    }
}

/// The same, with a filter query that returned these keys.
fn filtered<const N: usize, const K: usize>(issues: [Issue; N], keys: [&str; K]) -> Jira {
    Jira {
        filter_keys: Some(keys.map(str::to_owned).into()),
        ..jira(issues)
    }
}

pub(in crate::notes) fn settings<const N: usize>(rules: [Rule; N]) -> Settings {
    Settings {
        generated_at: "2026-12-08T10:30:00Z".into(),
        repository_url: Some(REPOSITORY.into()),
        run: Run {
            range_start: RangeStart {
                r#ref: "v1.0.0".into(),
                hash: "aaaa".into(),
                source: RangeStartSource::NewestTag,
            },
            range_end: RangeEnd {
                r#ref: "HEAD".into(),
                hash: "bbbb".into(),
            },
            shipped_ref: ShippedRef {
                r#ref: String::new(),
                source: ShippedRefSource::None,
            },
            remote: "origin".into(),
            jira_filter_jql: String::new(),
            jira_filter_url: String::new(),
        },
        groups: Vec::new(),
        rules: rules.into(),
        fail_on: Vec::new(),
    }
}

/// The condition `key` of the config with a regex.
pub(in crate::notes) fn when(key: &str, literal: &str) -> Condition {
    match Definition::find(key).unwrap().value {
        ValueKind::Regex(test) => Condition::Regex(test, parse_regex(literal).unwrap()),
        ValueKind::Bool(_) => panic!("{key} takes a boolean"),
    }
}

/// The condition `key` of the config with a boolean.
fn when_is(key: &str, wanted: bool) -> Condition {
    match Definition::find(key).unwrap().value {
        ValueKind::Bool(test) => Condition::Bool(test, wanted),
        ValueKind::Regex(_) => panic!("{key} takes a regex"),
    }
}

fn always() -> Condition {
    Condition::All(Vec::new())
}

/// A rule whose id shows what it does, such as `Fixes` for the group it adds.
pub(in crate::notes) fn rule<const N: usize>(id: &str, when: Condition, actions: [Action; N]) -> Rule {
    Rule {
        id: id.into(),
        name: None,
        when,
        actions: actions.into(),
    }
}

/// A rule that adds the commits under `when` to `group`.
fn group(group: &str, when: Condition) -> Rule {
    rule(group, when, [Action::AddGroup(group.into())])
}

fn skip(subject: &str) -> Rule {
    rule("skip", when("subject", subject), [Action::Skip])
}

fn tag(name: &str) -> Action {
    Action::Tag(name.into())
}

fn fail(reason: &str) -> Action {
    Action::Fail(reason.into())
}

/// The commits of each group, in alphabetical order of the groups.
fn commits_by_group(notes: &ReleaseNotes) -> Vec<(&str, Vec<&str>)> {
    notes
        .groups
        .iter()
        .map(|(name, group)| (name.as_str(), group.commits.iter().map(String::as_str).collect()))
        .collect()
}

fn step(rule: &str) -> RoutingStep {
    RoutingStep {
        rule: rule.into(),
        added_groups: Vec::new(),
        added_tags: Vec::new(),
        added_failures: Vec::new(),
        stopped: false,
    }
}

#[test]
fn a_ticket_lists_its_commits_in_commit_order() {
    let commits = [
        commit("c3", "FE-1: one"),
        commit("a1", "FE-1: two"),
        commit("b2", "FE-1: three"),
    ];
    let notes = build(&commits, &settings([]), Some(&jira([issue("FE-1", "Done", 1)])));
    assert_eq!(notes.tickets["FE-1"].commits, ["c3", "a1", "b2"]);
    assert_eq!(notes.commits_order, ["c3", "a1", "b2"]);
    assert_eq!(notes.commits["a1"].tickets, ["FE-1"]);
}

#[test]
fn groups_are_in_config_order_then_alphabetical_and_an_empty_one_is_left_out() {
    let commits = [
        commit("a1", "zeta: x"),
        commit("b2", "fix: y"),
        commit("c3", "feat: z"),
        commit("d4", "alpha: w"),
    ];
    let mut settings = settings([
        group("Zeta", when("subject", "/^zeta/")),
        group("Fixes", when("subject", "/^fix/")),
        group("Features", when("subject", "/^feat/")),
        group("Alpha", when("subject", "/^alpha/")),
    ]);
    settings.groups = ["Features", "Fixes", "Docs"].map(str::to_owned).into();
    let notes = build(&commits, &settings, None);
    assert_eq!(notes.groups_order, ["Features", "Fixes", "Alpha", "Zeta"]);
    assert_eq!(notes.groups["Fixes"].commits, ["b2"]);
}

#[test]
fn projects_are_in_config_order_then_alphabetical_with_the_configured_name_first() {
    let commits = [
        commit("a1", "ZZ-1: a"),
        commit("b2", "AA-1: b"),
        commit("c3", "FE-1: c"),
    ];
    let named = |key, name: &str, day| Issue {
        project_name: name.into(),
        ..issue(key, "Done", day)
    };
    let mut jira = jira([
        issue("ZZ-1", "Done", 1),
        named("AA-1", "Alpha (from Jira)", 2),
        named("FE-1", "Frontend (from Jira)", 3),
    ]);
    jira.projects = [("FE", "Frontend"), ("NONE", "Unused")]
        .map(|(key, name)| ProjectName {
            key: key.into(),
            name: name.into(),
        })
        .into();
    let notes = build(&commits, &settings([]), Some(&jira));
    assert_eq!(notes.projects_order, ["FE", "AA", "ZZ"]);
    assert_eq!(
        notes.projects["FE"],
        Project {
            key: "FE".into(),
            title: "Frontend".into(),
            tickets: vec!["FE-1".into()],
        }
    );
    assert_eq!(notes.projects["AA"].title, "Alpha (from Jira)");
    assert_eq!(notes.projects["ZZ"].title, "ZZ");
}

#[test]
fn a_project_configured_twice_keeps_its_first_place_and_its_last_name() {
    let mut jira = jira([]);
    jira.projects = [("FE", "First"), ("BE", "Backend"), ("FE", "Last")]
        .map(|(key, name)| ProjectName {
            key: key.into(),
            name: name.into(),
        })
        .into();
    let commits = [commit("a1", "BE-1: a"), commit("b2", "FE-1: b")];
    let notes = build(&commits, &settings([]), Some(&jira));
    assert_eq!(notes.projects_order, ["FE", "BE"]);
    assert_eq!(notes.projects["FE"].title, "Last");
}

#[test]
fn tickets_are_in_order_of_creation_then_by_key_number_and_unknown_ones_last() {
    let commits = [
        commit("a1", "FE-10: a"),
        commit("b2", "FE-9: b"),
        commit("c3", "FE-3: c"),
        commit("d4", "FE-1: Jira does not return it"),
        commit("e5", "FE-50: d"),
        commit("f6", "BE-70: e"),
    ];
    // This is 10:00 UTC, one hour after the others of that day.
    let later = Issue {
        created: Timestamp::parse("2026-01-02T08:00:00.000-0200"),
        ..issue("FE-50", "Done", 1)
    };
    let jira = jira([
        issue("FE-10", "Done", 2),
        issue("FE-9", "Done", 2),
        issue("BE-70", "Done", 2),
        issue("FE-3", "Done", 5),
        later,
    ]);
    let notes = build(&commits, &settings([]), Some(&jira));
    assert_eq!(notes.tickets_order, ["BE-70", "FE-9", "FE-10", "FE-50", "FE-3", "FE-1"]);
    assert_eq!(notes.tickets["FE-3"].created_at, "2026-01-05T09:00:00Z");
    assert_eq!(notes.tickets["FE-50"].created_at, "2026-01-02T08:00:00-02:00");
}

#[test]
fn a_ticket_that_jira_did_not_return_stays_with_its_key_and_project() {
    let notes = build(&[commit("a1", "FE-77: x")], &settings([]), Some(&jira([])));
    assert_eq!(
        notes.tickets["FE-77"],
        model::Ticket {
            key: "FE-77".into(),
            project: "FE".into(),
            title: String::new(),
            status: String::new(),
            created_at: String::new(),
            url: "https://acme.atlassian.net/browse/FE-77".into(),
            match_filter: true,
            missing_in_range: false,
            commits: vec!["a1".into()],
            tags: Vec::new(),
            fields: BTreeMap::new(),
        }
    );
}

#[test]
fn every_ticket_has_every_configured_field() {
    let fields =
        |entries: [(&str, &str); 2]| BTreeMap::from(entries.map(|(alias, value)| (alias.into(), value.into())));
    let known = Issue {
        fields: fields([("flagged", "Impediment"), ("not_configured", "x")]),
        ..issue("FE-1", "Done", 1)
    };
    let mut jira = jira([known]);
    jira.fields = vec!["flagged".into(), "fix_versions".into()];
    let commits = [commit("a1", "FE-1: x"), commit("b2", "FE-404: y")];
    let notes = build(&commits, &settings([]), Some(&jira));
    assert_eq!(notes.ticket_fields_order, ["flagged", "fix_versions"]);
    assert_eq!(
        notes.tickets["FE-1"].fields,
        fields([("flagged", "Impediment"), ("fix_versions", "")])
    );
    assert_eq!(
        notes.tickets["FE-404"].fields,
        fields([("flagged", ""), ("fix_versions", "")])
    );
}

#[test]
fn a_filter_keeps_the_tickets_outside_it_and_marks_them() {
    let commits = [commit("a1", "FE-1: in"), commit("b2", "FE-9: both\n\nAlso FE-1")];
    let mut jira = filtered([issue("FE-1", "Done", 1), issue("FE-9", "Done", 2)], ["FE-1"]);
    jira.patterns.body = Some(parse_regex("/FE-[0-9]+/").unwrap());
    let settings = settings([
        group("Outside", when_is("ticket_filter_match", false)),
        group("All", always()),
    ]);
    let notes = build(&commits, &settings, Some(&jira));
    assert_eq!(notes.tickets_order, ["FE-1", "FE-9"]);
    assert_eq!(notes.projects["FE"].tickets, ["FE-1", "FE-9"]);
    assert!(notes.tickets["FE-1"].match_filter);
    assert!(!notes.tickets["FE-9"].match_filter);
    assert_eq!(notes.commits["b2"].tickets, ["FE-9", "FE-1"]);
    assert_eq!(notes.commits["b2"].groups, ["Outside", "All"]);
    assert_eq!(notes.commits["a1"].groups, ["All"]);
    assert_eq!(notes.groups["Outside"].tickets_order, ["FE-1", "FE-9"]);
    assert_eq!(notes.groups["All"].tickets_order, ["FE-1", "FE-9"]);
}

#[test]
fn without_a_filter_every_ticket_matches_it() {
    let commits = [commit("a1", "FE-9: x"), commit("b2", "no ticket")];
    let outside = || when_is("ticket_filter_match", false);
    let settings = settings([
        group("Outside", outside()),
        group("Release", Condition::Not(Box::new(outside()))),
    ]);
    let notes = build(&commits, &settings, Some(&jira([issue("FE-9", "Done", 1)])));
    assert!(notes.tickets["FE-9"].match_filter);
    assert_eq!(commits_by_group(&notes), [("Release", vec!["a1", "b2"])]);
}

#[test]
fn a_filter_that_matched_nothing_puts_every_ticket_outside() {
    let commits = [commit("a1", "FE-1: x"), commit("b2", "no ticket")];
    let settings = settings([group("Outside", when_is("ticket_filter_match", false))]);
    let notes = build(&commits, &settings, Some(&filtered([], [])));
    assert_eq!(commits_by_group(&notes), [("Outside", vec!["a1"])]);
    assert!(!notes.tickets["FE-1"].match_filter);
}

#[test]
fn a_ticket_in_the_filter_that_no_commit_carries_is_missing() {
    let jira = filtered([issue("FE-1", "Done", 1), issue("FE-9", "To Do", 9)], ["FE-1", "FE-9"]);
    let notes = build(&[commit("a1", "FE-1: x")], &settings([]), Some(&jira));
    assert_eq!(notes.missing_tickets, ["FE-9"]);
    assert_eq!(
        notes.tickets["FE-9"],
        model::Ticket {
            key: "FE-9".into(),
            project: "FE".into(),
            title: "FE-9 title".into(),
            status: "To Do".into(),
            created_at: "2026-01-09T09:00:00Z".into(),
            url: "https://acme.atlassian.net/browse/FE-9".into(),
            match_filter: true,
            missing_in_range: true,
            commits: Vec::new(),
            tags: Vec::new(),
            fields: BTreeMap::new(),
        }
    );
    assert!(!notes.tickets["FE-1"].missing_in_range);
    assert_eq!(notes.tickets_order, ["FE-1", "FE-9"]);
    assert_eq!(notes.projects["FE"].tickets, ["FE-1", "FE-9"]);
    assert!(notes.groups.is_empty());
}

#[test]
fn a_missing_ticket_brings_its_project_and_joins_no_group() {
    let backend = Issue {
        project_name: "Backend".into(),
        ..issue("BE-2", "To Do", 2)
    };
    let jira = filtered([issue("FE-1", "Done", 1), backend], ["FE-1", "BE-2"]);
    let settings = settings([group("Frontend", when("subject", "/^FE/"))]);
    let notes = build(&[commit("a1", "FE-1: x")], &settings, Some(&jira));
    assert_eq!(notes.missing_tickets, ["BE-2"]);
    assert_eq!(notes.projects_order, ["BE", "FE"]);
    assert_eq!(notes.projects["BE"].tickets, ["BE-2"]);
    assert_eq!(notes.projects["BE"].title, "Backend");
    assert_eq!(notes.groups["Frontend"].tickets_order, ["FE-1"]);
}

#[test]
fn missing_tickets_are_oldest_first() {
    let jira = filtered([issue("FE-1", "To Do", 3), issue("FE-2", "To Do", 2)], ["FE-1", "FE-2"]);
    assert_eq!(build(&[], &settings([]), Some(&jira)).missing_tickets, ["FE-2", "FE-1"]);
}

#[test]
fn a_ticket_whose_commits_are_all_skipped_is_neither_missing_nor_in_the_notes() {
    let jira = filtered([issue("FE-1", "Done", 1)], ["FE-1"]);
    let notes = build(&[commit("a1", "FE-1: x")], &settings([skip("/^FE-1/")]), Some(&jira));
    assert_eq!(notes.missing_tickets, [""; 0]);
    assert!(notes.tickets.is_empty());
    assert_eq!(notes.tickets_order, [""; 0]);
    assert!(notes.projects.is_empty());
}

#[test]
fn without_jira_no_commit_carries_a_ticket() {
    let settings = settings([group("Features", when("subject", "/^feat/i"))]);
    let notes = build(&[commit("a1", "feat: FE-1 thing")], &settings, None);
    assert_eq!(commits_by_group(&notes), [("Features", vec!["a1"])]);
    assert!(notes.tickets.is_empty());
    assert!(notes.projects.is_empty());
    assert_eq!(notes.missing_tickets, [""; 0]);
    assert_eq!(notes.ticket_fields_order, [""; 0]);
    assert_eq!(notes.commits["a1"].tickets, [""; 0]);
}

#[test]
fn a_skipped_commit_is_only_in_the_skipped_commits_and_under_its_rule() {
    let commits = [
        commit("a1", "feat: x"),
        commit("b2", "Merge branch 'x' (#7)\n\nFE-2"),
        commit("c3", "chore: y"),
    ];
    let mut jira = jira([issue("FE-2", "Done", 1)]);
    jira.patterns.body = Some(parse_regex("/FE-[0-9]+/").unwrap());
    let settings = settings([
        Rule {
            name: Some("skip_merges".into()),
            ..rule(
                "skip_merges",
                when("subject", "/^merge/i"),
                [Action::Skip, Action::Break],
            )
        },
        rule(
            "routing[1]",
            when("subject", "/^feat/i"),
            [Action::AddGroup("Features".into())],
        ),
        rule(
            "routing[2]",
            when("subject", "/^never/"),
            [Action::AddGroup("Never".into())],
        ),
    ]);
    let notes = build(&commits, &settings, Some(&jira));

    assert_eq!(notes.commits_order, ["a1", "c3"]);
    assert_eq!(notes.commits.keys().collect::<Vec<_>>(), ["a1", "c3"]);
    assert_eq!(notes.ungrouped, ["c3"]);
    assert_eq!(notes.skipped_commits_order, ["b2"]);
    let skipped = SkippedCommit {
        hash: "b2".into(),
        short_hash: "b2".into(),
        url: format!("{REPOSITORY}/commit/b2"),
        topic: "Merge branch 'x' (#7)".into(),
        body: "Merge branch 'x' (#7)\n\nFE-2".into(),
        authors: vec!["Jane".into()],
        routed_by: vec![RoutingStep {
            stopped: true,
            ..step("skip_merges")
        }],
        already_shipped: false,
        shipped_evidence: Vec::new(),
    };
    assert_eq!(notes.skipped_commits, BTreeMap::from([("b2".into(), skipped)]));
    assert!(notes.tickets.is_empty());

    let plain = |kind| RuleAction {
        kind,
        group: String::new(),
        tag: String::new(),
        reason: String::new(),
    };
    let add_group = |name: &str| RuleAction {
        group: name.into(),
        ..plain(RuleActionKind::AddGroup)
    };
    assert_eq!(notes.rules_order, ["skip_merges", "routing[1]", "routing[2]"]);
    let expected = [
        RuleRecord {
            id: "skip_merges".into(),
            name: "skip_merges".into(),
            index: 0,
            actions: vec![plain(RuleActionKind::Skip), plain(RuleActionKind::Break)],
            commits: Vec::new(),
            skipped_commits: vec!["b2".into()],
        },
        RuleRecord {
            id: "routing[1]".into(),
            name: String::new(),
            index: 1,
            actions: vec![add_group("Features")],
            commits: vec!["a1".into()],
            skipped_commits: Vec::new(),
        },
        RuleRecord {
            id: "routing[2]".into(),
            name: String::new(),
            index: 2,
            actions: vec![add_group("Never")],
            commits: Vec::new(),
            skipped_commits: Vec::new(),
        },
    ];
    assert_eq!(notes.rules, expected.map(|rule| (rule.id.clone(), rule)).into());

    let routed_by = RoutingStep {
        added_groups: vec!["Features".into()],
        ..step("routing[1]")
    };
    assert_eq!(notes.commits["a1"].routed_by, [routed_by]);
    assert_eq!(notes.commits["c3"].routed_by, Vec::new());
}

#[test]
fn a_ticket_has_the_tags_of_its_commits_once_in_the_order_they_first_appear() {
    let commits = [
        commit("a1", "FE-1: ui tweak"),
        commit("b2", "FE-1: drop api"),
        commit("c3", "FE-1: x"),
    ];
    let settings = settings([
        rule("ui", when("subject", "/ui/"), [tag("ui")]),
        rule("api", when("subject", "/api/"), [tag("breaking"), tag("ui")]),
    ]);
    let notes = build(&commits, &settings, Some(&jira([issue("FE-1", "Done", 1)])));
    assert_eq!(notes.commits["a1"].tags, ["ui"]);
    assert_eq!(notes.commits["b2"].tags, ["breaking", "ui"]);
    assert_eq!(notes.commits["c3"].tags, [""; 0]);
    assert_eq!(notes.tickets["FE-1"].tags, ["ui", "breaking"]);
    let routed_by = RoutingStep {
        added_tags: vec!["breaking".into(), "ui".into()],
        ..step("api")
    };
    assert_eq!(notes.commits["b2"].routed_by, [routed_by]);
    let actions = &notes.rules["api"].actions;
    assert_eq!(actions[0].kind, RuleActionKind::Tag);
    assert_eq!([&actions[0].tag, &actions[1].tag], ["breaking", "ui"]);
}

#[test]
fn shipped_evidence_says_where_the_other_commit_is() {
    let trailer = || commit::EvidenceMethod::ShippedRefTrailer {
        shipped_ref: "origin/main".into(),
    };
    let with_evidence = |hash, message, evidence: &[(commit::EvidenceMethod, &str)]| Commit {
        shipped_evidence: evidence
            .iter()
            .map(|(method, other)| commit::ShippedEvidence {
                method: method.clone(),
                hash: (*other).into(),
            })
            .collect(),
        ..commit(hash, message)
    };
    let commits = [
        with_evidence(
            "a1",
            "fix: x",
            &[
                (trailer(), "ffff0000"),
                (commit::EvidenceMethod::XTrailer, "c3"),
                (commit::EvidenceMethod::PatchId, "b2"),
            ],
        ),
        with_evidence("b2", "skip me", &[(commit::EvidenceMethod::PatchId, "a1")]),
        commit("c3", "chore: z"),
    ];
    let notes = build(&commits, &settings([skip("/^skip/")]), None);

    let expected = |method, hash: &str, short: &str, location, shipped_ref: &str| ShippedEvidence {
        method,
        hash: hash.into(),
        short_hash: short.into(),
        url: format!("{REPOSITORY}/commit/{hash}"),
        location,
        r#ref: shipped_ref.into(),
    };
    assert!(notes.commits["a1"].already_shipped);
    assert_eq!(
        notes.commits["a1"].shipped_evidence,
        [
            expected(
                EvidenceMethod::ShippedRefTrailer,
                "ffff0000",
                "ffff000",
                EvidenceLocation::ShippedRef,
                "origin/main"
            ),
            expected(EvidenceMethod::XTrailer, "c3", "c3", EvidenceLocation::Commits, ""),
            expected(
                EvidenceMethod::PatchId,
                "b2",
                "b2",
                EvidenceLocation::SkippedCommits,
                ""
            ),
        ]
    );
    assert!(notes.skipped_commits["b2"].already_shipped);
    assert_eq!(
        notes.skipped_commits["b2"].shipped_evidence,
        [expected(
            EvidenceMethod::PatchId,
            "a1",
            "a1",
            EvidenceLocation::Commits,
            ""
        )]
    );
    assert!(!notes.commits["c3"].already_shipped);
    assert_eq!(notes.commits["c3"].shipped_evidence, Vec::new());
}

#[test]
fn an_empty_range_keeps_the_run_and_lists_the_rules() {
    let settings = settings([group("All", always())]);
    let notes = build(&[], &settings, None);
    assert_eq!(notes.run, settings.run);
    assert_eq!(notes.rules_order, ["All"]);
    assert_eq!(notes.rules["All"].commits, [""; 0]);
    assert!(notes.commits.is_empty());
    assert!(notes.skipped_commits.is_empty());
    assert_eq!(notes.gate_failures, Vec::new());
}

#[test]
fn the_body_pattern_adds_a_second_ticket() {
    let mut jira = jira([issue("FE-1", "Done", 1), issue("FE-2", "Done", 2)]);
    jira.patterns.body = Some(parse_regex("/refs ([a-z]+-[0-9]+)/i").unwrap());
    let commits = [commit("a1", "FE-1: fix\n\nAlso refs fe-2 and refs FE-1.")];
    let notes = build(&commits, &settings([]), Some(&jira));
    assert_eq!(notes.commits["a1"].tickets, ["FE-1", "FE-2"]);
    assert_eq!(notes.tickets["FE-2"].commits, ["a1"]);
}

#[test]
fn the_rules_see_the_evidence_and_the_ticket_data() {
    let shipped = Commit {
        shipped_evidence: vec![commit::ShippedEvidence {
            method: commit::EvidenceMethod::PatchId,
            hash: "c3".into(),
        }],
        ..commit("b2", "FE-2: picked")
    };
    let commits = [
        commit("a1", "FE-1: x"),
        shipped,
        commit("c3", "BE-3: Jira does not return it"),
    ];
    let hotfix = Issue {
        title: "Hotfix: login crash".into(),
        project_name: "Frontend".into(),
        ..issue("FE-1", "In Review", 1)
    };
    let jira = jira([hotfix, issue("FE-2", "Done", 2)]);
    let cases = [
        (when_is("already_shipped", true), "b2"),
        (when("body", "/picked/"), "b2"),
        (when("ticket_status_label", "/^in review/i"), "a1"),
        (when("ticket_title", "/^hotfix/i"), "a1"),
        (when("ticket_project_code", "/^BE$/"), "c3"),
        (when("ticket_project_name", "/^Frontend$/"), "a1"),
    ];
    for (condition, hash) in cases {
        let notes = build(&commits, &settings([group("Match", condition.clone())]), Some(&jira));
        assert_eq!(commits_by_group(&notes), [("Match", vec![hash])], "{condition:?}");
    }
}

#[test]
fn the_rules_see_the_project_name_of_each_ticket_and_the_notes_that_of_the_first() {
    let returned = Issue {
        project_name: "Frontend".into(),
        ..issue("FE-2", "Done", 1)
    };
    let commits = [commit("a1", "FE-1: not returned"), commit("b2", "FE-2: returned")];
    let settings = settings([group("Bare key", when("ticket_project_name", "/^FE$/"))]);
    let notes = build(&commits, &settings, Some(&jira([returned])));
    assert_eq!(commits_by_group(&notes), [("Bare key", vec!["a1"])]);
    assert_eq!(notes.projects["FE"].title, "Frontend");
}

#[test]
fn the_rules_see_the_configured_project_name() {
    let mut jira = jira([]);
    jira.projects = vec![ProjectName {
        key: "FE".into(),
        name: "Consumer".into(),
    }];
    let settings = settings([group("Consumer", when("ticket_project_name", "/^Consumer$/"))]);
    let notes = build(
        &[commit("a1", "FE-12: x"), commit("b2", "BE-1: y")],
        &settings,
        Some(&jira),
    );
    assert_eq!(commits_by_group(&notes), [("Consumer", vec!["a1"])]);
}

#[test]
fn a_group_lists_its_tickets_with_only_its_own_commits() {
    let commits = [
        commit("a1", "FE-2: feat: one"),
        commit("b2", "FE-1: feat: two"),
        commit("c3", "chore: no ticket"),
        commit("d4", "FE-2: fix: three"),
        commit("e5", "FE-2: feat: four"),
    ];
    let settings = settings([
        group("Features", when("subject", "/feat/")),
        group("Fixes", when("subject", "/fix|chore/")),
    ]);
    let jira = jira([issue("FE-1", "Done", 1), issue("FE-2", "Done", 2)]);
    let notes = build(&commits, &settings, Some(&jira));
    let expected = |commits: &[&str], tickets: &[(&str, &[&str])]| Group {
        commits: owned(commits),
        tickets: tickets
            .iter()
            .map(|(key, commits)| ((*key).to_owned(), owned(commits)))
            .collect(),
        tickets_order: tickets.iter().map(|(key, _)| (*key).to_owned()).collect(),
    };
    assert_eq!(
        notes.groups["Features"],
        expected(&["a1", "b2", "e5"], &[("FE-1", &["b2"]), ("FE-2", &["a1", "e5"])])
    );
    assert_eq!(notes.groups["Fixes"], expected(&["c3", "d4"], &[("FE-2", &["d4"])]));
}

#[test]
fn a_commit_in_no_group_is_ungrouped() {
    let commits = [
        commit("a1", "chore: x"),
        commit("b2", "feat: y"),
        commit("c3", "docs: z"),
    ];
    let notes = build(
        &commits,
        &settings([group("Features", when("subject", "/^feat/"))]),
        None,
    );
    assert_eq!(notes.ungrouped, ["a1", "c3"]);
    assert_eq!(notes.commits["a1"].groups, [""; 0]);
}

#[test]
fn a_kept_commit_has_its_raw_text_and_its_links() {
    let hash = "0123456789abcdef0123456789abcdef01234567";
    let commits = [commit(hash, "feat: add login (#7) and (#12)\n\nMore.")];
    let notes = build(&commits, &settings([]), None);
    let pull_request = |number| model::PullRequest {
        number,
        url: format!("{REPOSITORY}/pull/{number}"),
    };
    assert_eq!(
        notes.commits[hash],
        model::Commit {
            hash: hash.into(),
            short_hash: "0123456".into(),
            url: format!("{REPOSITORY}/commit/{hash}"),
            topic: "feat: add login (#7) and (#12)".into(),
            body: "feat: add login (#7) and (#12)\n\nMore.".into(),
            authors: vec!["Jane".into()],
            groups: Vec::new(),
            tags: Vec::new(),
            tickets: Vec::new(),
            pull_requests: vec![pull_request(7), pull_request(12)],
            routed_by: Vec::new(),
            already_shipped: false,
            shipped_evidence: Vec::new(),
        }
    );
    assert_eq!(notes.generated_at, "2026-12-08T10:30:00Z");
    assert_eq!(notes.repository_url, REPOSITORY);
}

#[test]
fn the_github_links_are_empty_without_a_repository() {
    let settings = Settings {
        repository_url: None,
        ..settings([])
    };
    let notes = build(&[commit("a1", "feat: x (#7)")], &settings, None);
    assert_eq!(notes.repository_url, "");
    assert_eq!(notes.commits["a1"].url, "");
    let pull_request = model::PullRequest {
        number: 7,
        url: String::new(),
    };
    assert_eq!(notes.commits["a1"].pull_requests, [pull_request]);
}

#[test]
fn the_jira_links_are_empty_without_jira_and_without_a_query() {
    let mut settings = settings([]);
    let links = |settings: &Settings, jira: Option<&Jira>| {
        let notes = build(&[], settings, jira);
        (notes.jira_url, notes.run.jira_filter_url)
    };
    let site = "https://acme.atlassian.net".to_owned();
    assert_eq!(links(&settings, Some(&jira([]))), (site.clone(), String::new()));

    settings.run.jira_filter_jql = "project=FE".into();
    let filter = format!("{site}/issues/?jql=project%3DFE");
    assert_eq!(links(&settings, Some(&jira([]))), (site, filter));
    assert_eq!(links(&settings, None), (String::new(), String::new()));
}

/// The settings and the tickets of the two gate tests.
fn gate_run(fail_on: &[GateCheck]) -> ReleaseNotes {
    let commits = [
        commit("a1", "FE-1: feat x"),
        commit("b2", "wip y"),
        commit("c3", "merge z"),
        commit("d4", "feat w"),
    ];
    let settings = Settings {
        fail_on: fail_on.into(),
        ..settings([
            rule("no wip", when("subject", "/wip/"), [fail("wip"), Action::Skip]),
            rule("FE-1", when("subject", "/^FE-1/"), [fail("late"), fail("wip")]),
            group("Features", when("subject", "/feat/")),
            skip("/merge/"),
        ])
    };
    let jira = filtered([issue("FE-1", "Done", 1), issue("FE-9", "To Do", 9)], ["FE-1", "FE-9"]);
    build(&commits, &settings, Some(&jira))
}

fn failure(check: GateCheck, reason: &str, commit: &str, ticket: &str) -> GateFailure {
    GateFailure {
        check,
        reason: reason.into(),
        commit: commit.into(),
        ticket: ticket.into(),
    }
}

#[test]
fn a_skip_never_hides_a_commit_with_a_gate_failure() {
    let notes = gate_run(&[]);
    assert_eq!(notes.commits_order, ["a1", "b2", "d4"]);
    assert_eq!(notes.skipped_commits_order, ["c3"]);
    assert_eq!(notes.rules["no wip"].commits, ["b2"]);
    assert_eq!(notes.rules["no wip"].actions[0].kind, RuleActionKind::Fail);
    assert_eq!(notes.rules["no wip"].actions[0].reason, "wip");
    let routed_by = RoutingStep {
        added_failures: vec!["wip".into()],
        stopped: true,
        ..step("no wip")
    };
    assert_eq!(notes.commits["b2"].routed_by, [routed_by]);
}

#[test]
fn gate_failures_are_those_of_the_rules_then_ungrouped_commits_then_missing_tickets() {
    let of_rules = [
        failure(GateCheck::Rule, "late", "a1", ""),
        failure(GateCheck::Rule, "wip", "a1", ""),
        failure(GateCheck::Rule, "wip", "b2", ""),
    ];
    let ungrouped = failure(GateCheck::Ungrouped, "commit is in no group", "b2", "");
    let missing = failure(
        GateCheck::MissingTickets,
        "ticket is in the Jira filter but no commit in the range carries it",
        "",
        "FE-9",
    );
    let cases = [
        (vec![], vec![]),
        (vec![GateCheck::Ungrouped], vec![ungrouped.clone()]),
        (vec![GateCheck::MissingTickets], vec![missing.clone()]),
        (
            vec![GateCheck::MissingTickets, GateCheck::Ungrouped],
            vec![ungrouped, missing],
        ),
    ];
    for (fail_on, run_wide) in cases {
        let expected = [of_rules.to_vec(), run_wide].concat();
        assert_eq!(gate_run(&fail_on).gate_failures, expected, "{fail_on:?}");
    }
}

/// Checks that `order` lists each key of `map` once.
fn assert_orders<V>(order: &[String], map: &BTreeMap<String, V>) {
    let mut sorted: Vec<&String> = order.iter().collect();
    sorted.sort();
    assert_eq!(sorted, map.keys().collect::<Vec<_>>());
}

proptest! {
    #[test]
    fn nothing_disappears_and_every_reference_resolves(
        messages in prop::collection::vec(
            "((FE|BE|OPS)-[1-4] )?(feat|fix|skip|wip|chore)( FE-[1-6])?",
            0..12,
        ),
        returned in prop::collection::btree_map("(FE|BE|OPS)-[1-6]", 1..28_u32, 0..8),
        filter_keys in prop::option::of(prop::collection::btree_set("(FE|BE)-[1-6]", 0..5)),
        evidence in prop::collection::vec(prop::option::of(0..14_usize), 12),
    ) {
        let commits: Vec<Commit> = messages
            .iter()
            .zip(evidence)
            .enumerate()
            .map(|(index, (message, other))| Commit {
                shipped_evidence: other
                    .map(|other| commit::ShippedEvidence {
                        method: commit::EvidenceMethod::XTrailer,
                        hash: format!("{other:040}"),
                    })
                    .into_iter()
                    .collect(),
                ..commit(&format!("{index:040}"), message)
            })
            .collect();
        let jira = Jira {
            patterns: TicketPatterns {
                subject: parse_regex("/^[A-Z]+-[0-9]+/").unwrap(),
                body: Some(parse_regex("/FE-[0-9]+/").unwrap()),
            },
            issues: returned.iter().map(|(key, day)| issue(key, "Done", *day)).collect(),
            filter_keys: filter_keys.clone(),
            ..jira([])
        };
        let settings = Settings {
            groups: vec!["Fixes".into()],
            fail_on: vec![GateCheck::Ungrouped, GateCheck::MissingTickets],
            ..settings([
                rule("wip", when("subject", "/wip/"), [fail("wip"), tag("wip")]),
                skip("/skip|wip/"),
                group("Features", when("subject", "/feat/")),
                group("Fixes", when("subject", "/fix/")),
                group("Outside", when_is("ticket_filter_match", false)),
            ])
        };
        let notes = build(&commits, &settings, Some(&jira));

        let hashes: Vec<&String> = commits.iter().map(|commit| &commit.hash).collect();
        let mut listed: Vec<&String> = notes.commits_order.iter().chain(&notes.skipped_commits_order).collect();
        listed.sort();
        prop_assert_eq!(listed, hashes, "every commit is kept or skipped, once");

        assert_orders(&notes.commits_order, &notes.commits);
        assert_orders(&notes.skipped_commits_order, &notes.skipped_commits);
        assert_orders(&notes.groups_order, &notes.groups);
        assert_orders(&notes.rules_order, &notes.rules);
        assert_orders(&notes.projects_order, &notes.projects);
        assert_orders(&notes.tickets_order, &notes.tickets);

        for (hash, commit) in &notes.commits {
            prop_assert_eq!(commit.groups.is_empty(), notes.ungrouped.contains(hash));
            prop_assert!(commit.groups.iter().all(|name| notes.groups[name].commits.contains(hash)));
            prop_assert!(commit.tickets.iter().all(|key| notes.tickets[key].commits.contains(hash)));
            prop_assert!(commit.routed_by.iter().all(|step| notes.rules[&step.rule].commits.contains(hash)));
        }
        for (hash, commit) in &notes.skipped_commits {
            prop_assert!(commit.routed_by.iter().all(|step| notes.rules[&step.rule].skipped_commits.contains(hash)));
        }
        let kept_evidence = notes.commits.values().flat_map(|commit| &commit.shipped_evidence);
        let skipped_evidence = notes.skipped_commits.values().flat_map(|commit| &commit.shipped_evidence);
        for evidence in kept_evidence.chain(skipped_evidence) {
            let (in_commits, in_skipped) = match evidence.location {
                EvidenceLocation::Commits => (true, false),
                EvidenceLocation::SkippedCommits => (false, true),
                EvidenceLocation::ShippedRef => (false, false),
                EvidenceLocation::Unknown => return Err(TestCaseError::fail("evidence without a location")),
            };
            prop_assert_eq!(notes.commits.contains_key(&evidence.hash), in_commits);
            prop_assert_eq!(notes.skipped_commits.contains_key(&evidence.hash), in_skipped);
        }
        for (name, group) in &notes.groups {
            assert_orders(&group.tickets_order, &group.tickets);
            prop_assert!(group.commits.iter().all(|hash| notes.commits[hash].groups.contains(name)));
            for (key, commits) in &group.tickets {
                prop_assert!(!commits.is_empty());
                prop_assert!(commits.iter().all(|hash| group.commits.contains(hash)));
                prop_assert!(commits.iter().all(|hash| notes.commits[hash].tickets.contains(key)));
            }
        }
        for (key, ticket) in &notes.tickets {
            prop_assert!(notes.projects[&ticket.project].tickets.contains(key));
            prop_assert!(ticket.commits.iter().all(|hash| notes.commits[hash].tickets.contains(key)));
            prop_assert_eq!(ticket.missing_in_range, notes.missing_tickets.contains(key));
            prop_assert_eq!(ticket.missing_in_range, ticket.commits.is_empty());
            prop_assert_eq!(ticket.match_filter, filter_keys.as_ref().is_none_or(|keys| keys.contains(key)));
        }
        for failure in &notes.gate_failures {
            match failure.check {
                GateCheck::Rule | GateCheck::Ungrouped => prop_assert!(notes.commits.contains_key(&failure.commit)),
                GateCheck::MissingTickets => prop_assert!(notes.missing_tickets.contains(&failure.ticket)),
                GateCheck::Unknown => return Err(TestCaseError::fail("a failure without a check")),
            }
        }
    }
}
