use std::collections::BTreeSet;

use super::super::parse_regex;
use super::*;

/// Makes the condition of a regex key.
fn regex(key: &str, literal: &str) -> Condition {
    match Definition::find(key).unwrap().value {
        ValueKind::Regex(test) => Condition::Regex(test, parse_regex(literal).unwrap()),
        ValueKind::Bool(_) => panic!("{key} takes no regex"),
    }
}

/// Makes the condition of a bool key.
fn boolean(key: &str, wanted: bool) -> Condition {
    match Definition::find(key).unwrap().value {
        ValueKind::Bool(test) => Condition::Bool(test, wanted),
        ValueKind::Regex(_) => panic!("{key} takes no bool"),
    }
}

/// A condition with a set answer.
fn fixed(answer: bool) -> Condition {
    Condition::Bool(|_, answer| answer, answer)
}

fn not(condition: Condition) -> Condition {
    Condition::Not(Box::new(condition))
}

fn with_tickets<const N: usize>(tickets: [Ticket<'_>; N]) -> Commit<'_> {
    Commit {
        tickets: tickets.into(),
        ..Commit::default()
    }
}

#[test]
fn all_holds_when_every_condition_holds() {
    for (answers, expected) in [
        (vec![], true),
        (vec![true, true], true),
        (vec![true, false], false),
        (vec![false, true], false),
    ] {
        let condition = Condition::All(answers.iter().copied().map(fixed).collect());
        assert_eq!(condition.holds(&Commit::default()), expected, "{answers:?}");
    }
}

#[test]
fn any_holds_when_one_condition_holds() {
    for (answers, expected) in [
        (vec![], false),
        (vec![false, false], false),
        (vec![false, true], true),
        (vec![true, false], true),
    ] {
        let condition = Condition::Any(answers.iter().copied().map(fixed).collect());
        assert_eq!(condition.holds(&Commit::default()), expected, "{answers:?}");
    }
}

#[test]
fn not_holds_when_its_condition_does_not() {
    assert!(!not(fixed(true)).holds(&Commit::default()));
    assert!(not(Condition::All(vec![fixed(true), fixed(false)])).holds(&Commit::default()));
}

#[test]
fn any_asks_no_condition_after_the_first_that_holds() {
    let never_asked = Condition::Bool(|_, _| panic!("asked the second condition"), true);
    assert!(Condition::Any(vec![fixed(true), never_asked]).holds(&Commit::default()));
}

#[test]
fn subject_and_body_match_their_own_text() {
    let commit = Commit {
        subject: "Feat: x",
        body: "Feat: x\n\nBREAKING CHANGE: y",
        ..Commit::default()
    };
    assert!(regex("subject", "/^feat/i").holds(&commit));
    assert!(!regex("subject", "/^x/").holds(&commit));
    assert!(!regex("subject", "/BREAKING/").holds(&commit));
    assert!(regex("body", "/^BREAKING CHANGE:/m").holds(&commit));
    assert!(!regex("body", "/^BREAKING CHANGE:/").holds(&commit));
}

#[test]
fn already_shipped_compares_the_flag_with_the_wanted_value() {
    for (shipped, wanted) in [(true, true), (true, false), (false, true), (false, false)] {
        let commit = Commit {
            already_shipped: shipped,
            ..Commit::default()
        };
        assert_eq!(
            boolean("already_shipped", wanted).holds(&commit),
            shipped == wanted,
            "shipped {shipped}, wanted {wanted}"
        );
    }
}

#[test]
fn ticket_filter_match_holds_when_one_ticket_has_the_wanted_value() {
    let inside = Ticket {
        in_filter: true,
        ..Ticket::default()
    };
    let outside = Ticket::default();
    let mixed = with_tickets([inside.clone(), outside]);
    let all_inside = with_tickets([inside]);

    assert!(boolean("ticket_filter_match", true).holds(&mixed));
    assert!(boolean("ticket_filter_match", false).holds(&mixed));
    assert!(boolean("ticket_filter_match", true).holds(&all_inside));
    assert!(!boolean("ticket_filter_match", false).holds(&all_inside));
}

#[test]
fn every_ticket_is_in_the_filter_is_written_with_not() {
    let inside = Ticket {
        in_filter: true,
        ..Ticket::default()
    };
    let every_ticket_inside = not(boolean("ticket_filter_match", false));

    assert!(every_ticket_inside.holds(&with_tickets([inside.clone()])));
    assert!(!every_ticket_inside.holds(&with_tickets([inside, Ticket::default()])));
}

#[test]
fn each_ticket_regex_reads_its_own_text_of_any_ticket() {
    let ticket = Ticket {
        status: "a status",
        title: "a title",
        project_key: "a key",
        project_name: "a name",
        in_filter: false,
    };
    let commit = with_tickets([Ticket::default(), ticket]);
    for (key, literal) in [
        ("ticket_status_label", "/^a status$/"),
        ("ticket_title", "/^a title$/"),
        ("ticket_project_code", "/^a key$/"),
        ("ticket_project_name", "/^a name$/"),
    ] {
        assert!(regex(key, literal).holds(&commit), "{key} does not match {literal}");
        assert!(!regex(key, "/other/").holds(&commit), "{key} matches another text");
    }
}

#[test]
fn a_ticket_condition_never_holds_for_missing_data() {
    let no_tickets = Commit::default();
    let no_data = with_tickets([Ticket::default()]);
    for definition in DEFINITIONS.iter().filter(|definition| definition.needs_jira) {
        match definition.value {
            ValueKind::Regex(_) => {
                let matches_everything = regex(definition.key, "/.*/");
                assert!(!matches_everything.holds(&no_tickets), "{}", definition.key);
                assert!(!matches_everything.holds(&no_data), "{}", definition.key);
            }
            ValueKind::Bool(_) => {
                assert!(!boolean(definition.key, true).holds(&no_tickets), "{}", definition.key);
                assert!(!boolean(definition.key, false).holds(&no_tickets), "{}", definition.key);
            }
        }
    }
}

#[test]
fn conditions_combine_to_match_a_revert_but_not_a_reapply() {
    let condition = Condition::All(vec![
        regex("subject", r"/^(revert|reapply)\b/i"),
        not(regex("subject", r"/^reapply\b/i")),
    ]);
    for (subject, expected) in [("revert: x", true), ("Reapply: x", false), ("fix: x", false)] {
        let commit = Commit {
            subject,
            ..Commit::default()
        };
        assert_eq!(condition.holds(&commit), expected, "{subject}");
    }
}

#[test]
fn every_key_is_unique_described_and_found() {
    let keys: BTreeSet<_> = DEFINITIONS.iter().map(|definition| definition.key).collect();
    assert_eq!(keys.len(), DEFINITIONS.len());
    for definition in DEFINITIONS {
        assert!(!definition.description.is_empty(), "{}", definition.key);
        assert_eq!(Definition::find(definition.key).unwrap().key, definition.key);
    }
    assert!(Definition::find("subjet").is_none());
}

#[test]
fn exactly_the_ticket_conditions_need_jira() {
    for definition in DEFINITIONS {
        assert_eq!(
            definition.needs_jira,
            definition.key.starts_with("ticket_"),
            "{}",
            definition.key
        );
    }
}
