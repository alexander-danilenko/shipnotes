use std::fs;

use serde_json::Value;

use super::*;

#[test]
fn a_gate_failure_names_its_commit_or_its_ticket() {
    let case = concat!(env!("CARGO_MANIFEST_DIR"), "/testdata/cases/gate_failures.json");
    let mut case: Value = serde_json::from_str(&fs::read_to_string(case).unwrap()).unwrap();
    let notes: ReleaseNotes = serde_json::from_value(case["notes"].take()).unwrap();
    let mut out = Vec::new();

    let outcome = report_gate(&notes, &mut Console::new(&mut out, false));

    assert_eq!(outcome, Outcome::GateFailed);
    let commit = &notes.commits["3333333bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"];
    let expected = format!(
        "\n🚫 Release gate failed (2)\n   ticket not in this release's filter: 3333333 {}\n   \
        ticket is in the Jira filter but no commit in the range carries it: FE-9 {}\n",
        commit.topic, notes.tickets["FE-9"].title
    );
    assert_eq!(String::from_utf8(out).unwrap(), expected);
}

#[test]
fn each_config_check_has_its_check_in_the_notes() {
    assert_eq!(gate_check(FailCheck::MissingTickets), GateCheck::MissingTickets);
    assert_eq!(gate_check(FailCheck::Ungrouped), GateCheck::Ungrouped);
}

#[test]
fn the_schema_url_has_the_tag_of_a_release_and_the_main_branch_for_a_development_version() {
    let base = "https://raw.githubusercontent.com/alexander-danilenko/shipnotes";
    for (version, git_ref) in [
        ("2.0.0", "v2.0.0"),
        ("2.0.0-rc.1", "v2.0.0-rc.1"),
        ("2.0.0-dev", "master"),
    ] {
        assert_eq!(
            schema_url(version),
            format!("{base}/{git_ref}/schema/shipnotes-output.schema.json")
        );
    }
}
