use serde_json::json;

use super::*;
use crate::notes::model::{Commit, EvidenceLocation, EvidenceMethod, GateCheck, RangeStartSource, RuleActionKind};
use crate::render::markdown;

/// Returns the message of the error for a document.
fn error(document: &str) -> String {
    match read(document).unwrap_err() {
        ReadError::Invalid(error) => error.to_string(),
        other @ ReadError::OtherVersion { .. } => other.to_string(),
    }
}

/// Returns a document with this `$schema`.
fn with_schema(url: &str) -> String {
    json!({ "$schema": url }).to_string()
}

#[test]
fn a_document_of_1_x_2_x_or_a_branch_is_accepted_and_so_is_one_without_a_schema() {
    let version = concat!("https://x/shipnotes/v", env!("CARGO_PKG_VERSION"), "/schema/s.json");
    for url in [
        "https://x/shipnotes/v1.4.2/schema/s.json",
        "https://x/shipnotes/v2.0.0/schema/s.json",
        "https://x/shipnotes/v2.0.0-rc.1/schema/s.json",
        "https://x/shipnotes/master/schema/s.json",
        "https://x/shipnotes/v3-rust/schema/s.json",
        "https://x/shipnotes/v3.x.1/schema/s.json",
        "",
        version,
    ] {
        assert!(read(&with_schema(url)).is_ok(), "{url}");
    }
    assert!(read(r#"{ "$schema": null }"#).is_ok());
    assert_eq!(read("{}").unwrap(), ReleaseNotes::default());
}

#[test]
fn a_document_of_another_major_version_is_refused_even_with_unknown_keys() {
    for (version, major) in [("v3.0.0", "3"), ("v12.1.0-rc.1", "12"), ("v0.5.1", "0")] {
        let url = format!("https://x/shipnotes/{version}/schema/s.json");
        let document = json!({ "$schema": url, "new_key": 1 }).to_string();
        let expected = format!(
            "shipnotes {major} wrote it, but this version reads only documents of shipnotes 1 and 2 (its $schema is \
            {url})"
        );
        assert_eq!(error(&document), expected);
    }
}

#[test]
fn a_missing_key_and_null_give_the_empty_value() {
    let notes = read(
        r#"{
            "generated_at": null,
            "run": { "range_start": { "source": null } },
            "commits": { "a": null, "b": { "topic": "fix: b", "authors": null, "already_shipped": null } },
            "commits_order": ["b", null],
            "groups": null,
            "rules": { "r": { "index": null, "actions": [{ "kind": null }] } }
        }"#,
    )
    .unwrap();

    assert_eq!(notes.commits["a"], Commit::default());
    let expected = Commit {
        topic: "fix: b".to_owned(),
        ..Commit::default()
    };
    assert_eq!(notes.commits["b"], expected);
    assert_eq!(notes.commits_order, ["b", ""]);
    assert_eq!(notes.run.range_start.source, RangeStartSource::Unknown);
    assert_eq!(notes.rules["r"].index, 0);
    assert_eq!(notes.rules["r"].actions[0].kind, RuleActionKind::Unknown);
    assert_eq!(read("null").unwrap(), ReleaseNotes::default());
}

#[test]
fn a_template_reads_an_unknown_choice_as_an_empty_text() {
    let notes = read(r#"{ "gate_failures": [{}], "commits": { "a": { "shipped_evidence": [{}] } } }"#).unwrap();
    let evidence = &notes.commits["a"].shipped_evidence[0];
    assert_eq!(evidence.method, EvidenceMethod::Unknown);
    assert_eq!(evidence.location, EvidenceLocation::Unknown);
    assert_eq!(notes.gate_failures[0].check, GateCheck::Unknown);

    let template = "[{{ run.range_start.source }}{{ run.shipped_ref.source }}{{ gate_failures[0].check }}]";
    assert_eq!(markdown::render(template, &notes, "").unwrap(), "[]");
}

#[test]
fn an_error_names_the_keys_that_lead_to_the_problem() {
    for (document, expected) in [
        (r#"{ "summary": 1 }"#, "unknown field `summary`, expected one of"),
        (
            r#"{ "commits": { "abc": { "note": 1 } } }"#,
            "commits: abc: unknown field `note`",
        ),
        (
            r#"{ "commits": { "abc": { "authors": ["x", 1] } } }"#,
            "commits: abc: authors: 1: invalid type: integer `1`, expected a string",
        ),
        (
            r#"{ "gate_failures": [{ "check": "x" }] }"#,
            "gate_failures: 0: check: unknown variant `x`",
        ),
        (
            r#"{ "gate_failures": [{ "check": { "rule": null } }] }"#,
            "gate_failures: 0: check: invalid type: map",
        ),
        (
            r#"{ "rules": { "r": { "index": -1 } } }"#,
            "rules: r: index: invalid value: integer `-1`",
        ),
        (
            r#"{ "tickets": { "A-1": { "match_filter": "yes" } } }"#,
            "tickets: A-1: match_filter: invalid type: string",
        ),
        (r#"{ "commits_order": {} }"#, "commits_order: invalid type: map"),
        (r#"{ "commits": [] }"#, "commits: invalid type: sequence"),
        (r#"{ "commits": "x" }"#, "commits: invalid type: string"),
        // The items of a list are not the fields of an object.
        (
            r#"{ "run": { "range_end": ["HEAD", "abc"] } }"#,
            "run: range_end: invalid type: sequence",
        ),
        (r#"{ "$schema": 1 }"#, "$schema: invalid type: integer"),
        ("[]", "invalid type: sequence"),
        ("{} {}", "trailing characters at line 1 column 4"),
        ("# Release notes", "expected value at line 1 column 1"),
        ("", "EOF while parsing a value"),
    ] {
        let message = error(document);
        assert!(message.starts_with(expected), "{document}: {message}");
    }
}
