use super::*;
use crate::routing::parse_regex;

/// Finds the keys in a commit with this message.
fn keys(subject: &str, body: Option<&str>, message: &str) -> Vec<String> {
    patterns(subject, body).keys(&commit(message))
}

fn patterns(subject: &str, body: Option<&str>) -> TicketPatterns {
    TicketPatterns {
        subject: parse_regex(subject).unwrap(),
        body: body.map(|literal| parse_regex(literal).unwrap()),
    }
}

fn commit(message: &str) -> Commit {
    Commit {
        hash: "a1".into(),
        authors: Vec::new(),
        topic: message.lines().next().unwrap_or_default().into(),
        message: message.into(),
        shipped_evidence: Vec::new(),
    }
}

#[test]
fn a_pattern_without_a_group_gives_the_whole_match() {
    assert_eq!(keys("/FE-[0-9]+/", None, "FE-1, FE-2: x"), ["FE-1", "FE-2"]);
}

#[test]
fn a_pattern_with_a_group_gives_its_first_group() {
    let found = keys("/refs ([A-Z]+-[0-9]+)( now)?/", None, "refs FE-1 now");
    assert_eq!(found, ["FE-1"]);
}

#[test]
fn a_group_that_takes_no_part_or_is_blank_gives_no_key() {
    assert_eq!(keys("/x|(FE-1)/", None, "x"), [""; 0]);
    assert_eq!(keys("/x( *)/", None, "x  "), [""; 0]);
}

#[test]
fn a_key_is_trimmed_and_in_upper_case() {
    assert_eq!(keys("/^[a-z]+-[0-9]+ /i", None, "fe-1 x"), ["FE-1"]);
}

#[test]
fn a_key_is_listed_once_the_subject_first() {
    let found = keys("/fe-[0-9]+/i", Some("/FE-[0-9]+/"), "fe-3 x\n\nFE-1, FE-3 and FE-2");
    assert_eq!(found, ["FE-3", "FE-1", "FE-2"]);
}

#[test]
fn without_a_body_pattern_the_body_is_not_read() {
    assert_eq!(keys("/FE-[0-9]+/", None, "FE-1\n\nFE-2"), ["FE-1"]);
}

#[test]
fn the_keys_of_all_commits_are_listed_once() {
    let commits = [commit("FE-2: a"), commit("FE-1: b"), commit("FE-2: c"), commit("d")];
    let found = patterns("/FE-[0-9]+/", None).keys_of_all(&commits);
    assert_eq!(found.into_iter().collect::<Vec<_>>(), ["FE-1", "FE-2"]);
}

#[test]
fn a_key_names_its_project() {
    let cases = [
        ("FE-12", "FE"),
        ("MY-APP-3", "MY-APP"),
        ("HOTFIX", "HOTFIX"),
        ("-1", "-1"),
    ];
    for (key, project) in cases {
        assert_eq!(project_of(key), project, "{key}");
    }
}

#[test]
fn a_ticket_url_has_only_the_origin_of_the_site() {
    let cases = [
        ("https://acme.atlassian.net", "https://acme.atlassian.net/browse/FE-1"),
        (
            "https://acme.atlassian.net/jira/",
            "https://acme.atlassian.net/browse/FE-1",
        ),
        ("http://jira.test:8080/x?y#z", "http://jira.test:8080/browse/FE-1"),
        ("https://user:secret@jira.test", "https://jira.test/browse/FE-1"),
    ];
    for (site, expected) in cases {
        let jira = Jira {
            patterns: patterns("/x/", None),
            projects: Vec::new(),
            fields: Vec::new(),
            site: Url::parse(site).unwrap(),
            issues: Vec::new(),
            filter_keys: None,
        };
        assert_eq!(jira.resolve(&BTreeSet::from(["FE-1"]))[0].ticket.url, expected);
    }
}
