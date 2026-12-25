use serde_json::{Value, json};
use wiremock::matchers::path;
use wiremock::{Mock, MockServer, ResponseTemplate};

use super::*;
use crate::commit::Commit;
use crate::config::Source;
use crate::jira::tests::{client, json_answer, keys, sent};
use crate::notes::{self, Jira, Settings, TicketPatterns};

/// The entry `alias = field` of the config, set in a variable.
fn entry(alias: &str, field: &str) -> JiraField {
    JiraField {
        alias: alias.to_owned(),
        field: field.to_owned(),
        source: Source::Variable("FIELDS".to_owned()),
    }
}

/// Starts a Jira that answers a request for its fields with `list`, and every search with `search`.
async fn jira(list: ResponseTemplate, search: ResponseTemplate) -> MockServer {
    let server = MockServer::start().await;
    for (endpoint, answer) in [("/rest/api/3/field", list), ("/rest/api/3/search/jql", search)] {
        Mock::given(path(endpoint)).respond_with(answer).mount(&server).await;
    }
    server
}

fn field_list() -> ResponseTemplate {
    json_answer(json!([
        {"id": "summary", "name": "Summary"},
        {"id": "status", "name": "Status"},
        {"id": "customfield_10002", "name": "Flagged", "custom": true},
        {"id": "customfield_10100", "name": "Department"},
        {"id": "customfield_10233", "name": "Department"},
        {"id": "customfield_10300", "name": "Criteria"},
        {"id": "customfield_10400", "name": "customfield_10002"},
        {"id": "customfield_10500", "name": null},
    ]))
}

/// Answers a search with one ticket `PROJ-1`.
fn ticket(fields: &Value) -> ResponseTemplate {
    json_answer(json!({"issues": [{"key": "PROJ-1", "fields": fields}]}))
}

/// Returns how many requests for the list of fields `server` got.
async fn list_requests(server: &MockServer) -> usize {
    let requests = server.received_requests().await.unwrap();
    requests
        .iter()
        .filter(|request| request.url.path().ends_with("/field"))
        .count()
}

/// Returns the values as pairs, in alphabetical order of the aliases.
fn pairs(values: &BTreeMap<String, String>) -> Vec<(&str, &str)> {
    values
        .iter()
        .map(|(alias, value)| (alias.as_str(), value.as_str()))
        .collect()
}

#[test]
fn a_value_becomes_one_readable_text() {
    for (json, expected) in [
        ("null", ""),
        (r#""""#, ""),
        (r#""Payments""#, "Payments"),
        (r#""a \"b\"\n\ud83d\ude00""#, "a \"b\"\n\u{1f600}"),
        (r#""2026-01-15T10:30:00.000+0000""#, "2026-01-15T10:30:00.000+0000"),
        ("true", "true"),
        ("false", "false"),
        (r#"{"self":"https://x/1","value":"High","id":"1"}"#, "High"),
        (
            r#"{"accountId":"5b1","displayName":"Jane Smith","name":"jane"}"#,
            "Jane Smith",
        ),
        (r#"{"id":"9","key":"PROJ"}"#, "PROJ"),
        (r#"{"key":"K","value":"V","name":"N"}"#, "N"),
        (r#"{"displayName":null,"name":"jane"}"#, "jane"),
        (r#"{"displayName":"","name":"jane"}"#, ""),
        (r#"{"type":"document","name":"Guide"}"#, "Guide"),
        (r#"{"value":{"name":"Inner"}}"#, "Inner"),
        (r#"{"value":["a",{"value":2.0}]}"#, "a, 2"),
        ("[]", ""),
        (r#"["ui", "backend"]"#, "ui, backend"),
        (
            r#"[{"id":"1","name":"1.2.0"},{"id":"2","name":"1.2.1"}]"#,
            "1.2.0, 1.2.1",
        ),
        (r#"["a", null, "", [], ["b", "c"], 1]"#, "a, b, c, 1"),
    ] {
        let raw: &RawValue = serde_json::from_str(json).unwrap();
        assert_eq!(readable(raw, MAX_DEPTH).as_deref(), Ok(expected), "{json}");
    }
}

#[test]
fn a_number_has_no_exponent_and_no_empty_fraction() {
    for (json, expected) in [
        ("3", "3"),
        ("3.0", "3"),
        ("-2.50", "-2.5"),
        ("1e3", "1000"),
        ("1E-7", "0.0000001"),
        ("0.1", "0.1"),
        ("-0", "0"),
        ("-0.0", "-0"),
        ("12345678901234567", "12345678901234567"),
        ("9223372036854775807", "9223372036854775807"),
        // A larger number is a float, and keeps only the digits that a float has.
        ("9223372036854775808", "9223372036854776000"),
        ("12345678901234567890", "12345678901234567000"),
        ("0.12345678901234567890", "0.12345678901234568"),
        ("1e21", "1000000000000000000000"),
        ("1e400", "1e400"),
    ] {
        let raw: &RawValue = serde_json::from_str(json).unwrap();
        assert_eq!(readable(raw, MAX_DEPTH).as_deref(), Ok(expected), "{json}");
    }
}

#[test]
fn a_value_that_cannot_be_shown_whole_says_why() {
    let no_text = "the value has no displayName, name, value or key to show";
    let rich_text = "shipnotes cannot show rich text yet";
    for (json, expected) in [
        ("{}", no_text),
        (r#"{"id":"9","self":"https://x/9"}"#, no_text),
        (r#"{"name":null}"#, no_text),
        (r#"[{"value":"A"},{"id":"2"}]"#, no_text),
        (r#"{"type":"doc","version":1,"content":[]}"#, rich_text),
        (r#"{"value":{"type":"doc","name":"x"}}"#, rich_text),
        (r#""half \ud83d""#, "the value cannot be read ("),
    ] {
        let raw: &RawValue = serde_json::from_str(json).unwrap();
        let message = readable(raw, MAX_DEPTH).unwrap_err();
        assert!(message.starts_with(expected), "{json}: {message}");
    }
}

#[test]
fn only_a_name_that_a_template_can_read_is_an_alias() {
    for alias in ["a", "flagged", "fix_versions", "a1_"] {
        assert!(is_template_name(alias), "{alias}");
    }
    for alias in ["", "fix-version", "Flagged", "fIx", "1a", "_a", "a b", "é", "a\n"] {
        assert!(!is_template_name(alias), "{alias}");
    }
}

#[tokio::test]
async fn every_usable_alias_is_on_the_ticket_and_every_other_field_has_one_problem() {
    let search = ticket(&json!({
        "summary": "Login",
        "customfield_10002": [{"self": "https://x", "value": "Impediment", "id": "10000"}],
        "customfield_10300": {"type": "doc", "version": 1, "content": []},
        "customfield_10400": "found by a name that is also an ID",
    }));
    let server = jira(field_list(), search).await;
    let entries = [
        entry("flagged", "Flagged"),
        entry("flag_id", "customfield_10002"),
        entry("flaged", "Flaged"),
        entry("department", "Department"),
        entry("criteria", "Criteria"),
        entry("fix-version", "fixVersions"),
        entry("flagged", "labels"),
    ];
    let loaded = client(&server.uri())
        .load(&keys(&["PROJ-1"]), &entries, None)
        .await
        .unwrap();
    assert_eq!(
        loaded.aliases,
        ["flagged", "flag_id", "flaged", "department", "criteria"]
    );
    assert_eq!(
        pairs(&loaded.issues[0].fields),
        [
            ("criteria", ""),
            ("department", ""),
            ("flag_id", "Impediment"),
            ("flaged", ""),
            ("flagged", "Impediment"),
        ]
    );
    assert_eq!(
        sent(&server, "fields").await,
        ["summary,status,created,project,customfield_10002,customfield_10300"]
    );
    assert_eq!(
        loaded.field_problems,
        [
            "fix-version (variable FIELDS): this entry is skipped, because a template cannot read the alias. Start it \
             with a lowercase letter, and use only lowercase letters, digits and _",
            "flagged (variable FIELDS): this entry is skipped, because an earlier one has the same alias",
            "flaged (variable FIELDS): Jira has no field with the ID or the name \"Flaged\"",
            "department (variable FIELDS): more than one Jira field has this name. Use one of the IDs: \
             customfield_10100, customfield_10233",
            "criteria (variable FIELDS): shipnotes cannot show rich text yet",
        ]
    );
}

#[tokio::test]
async fn a_field_that_every_issue_needs_is_asked_for_once_and_can_have_an_alias() {
    let search = ticket(&json!({"summary": "Login", "status": {"name": "Done"}}));
    let server = jira(field_list(), search).await;
    let entries = [entry("title", "summary"), entry("state", "Status")];
    let loaded = client(&server.uri())
        .load(&keys(&["PROJ-1"]), &entries, None)
        .await
        .unwrap();
    assert_eq!(pairs(&loaded.issues[0].fields), [("state", "Done"), ("title", "Login")]);
    assert_eq!((&*loaded.issues[0].title, &*loaded.issues[0].status), ("Login", "Done"));
    assert_eq!(sent(&server, "fields").await, ["summary,status,created,project"]);
}

#[tokio::test]
async fn a_problem_on_many_tickets_is_told_once_and_the_other_tickets_keep_their_value() {
    let list = json!({"issues": [
        {"key": "A-1", "fields": {"customfield_10002": {"id": "1"}}},
        {"key": "A-2", "fields": {"customfield_10002": {"id": "2"}}},
        {"key": "A-3", "fields": {"customfield_10002": {"value": "Yes"}}},
        {"key": "A-4", "fields": {}},
        {"key": "A-5"},
    ]});
    let server = jira(field_list(), json_answer(list)).await;
    let entries = [entry("flagged", "Flagged")];
    let loaded = client(&server.uri())
        .load(&keys(&["A-1"]), &entries, None)
        .await
        .unwrap();
    let values: Vec<_> = loaded
        .issues
        .iter()
        .map(|issue| issue.fields["flagged"].as_str())
        .collect();
    assert_eq!(values, ["", "", "Yes", "", ""]);
    assert_eq!(loaded.field_problems.len(), 1);
}

#[tokio::test]
async fn a_value_that_is_hard_to_parse_does_not_stop_the_run() {
    let body =
        r#"{"issues": [{"key": "PROJ-1", "fields": {"customfield_10002": 1e400, "customfield_10300": "\ud83d"}}]}"#;
    let server = jira(field_list(), ResponseTemplate::new(200).set_body_string(body)).await;
    let entries = [entry("size", "Flagged"), entry("text", "Criteria")];
    let loaded = client(&server.uri())
        .load(&keys(&["PROJ-1"]), &entries, None)
        .await
        .unwrap();
    assert_eq!(pairs(&loaded.issues[0].fields), [("size", "1e400"), ("text", "")]);
    assert_eq!(loaded.field_problems.len(), 1);
}

#[tokio::test]
async fn a_value_that_is_nested_too_deeply_is_blank_and_does_not_crash_the_run() {
    let value = format!("{}{}", "[".repeat(5000), "]".repeat(5000));
    let body = format!(r#"{{"issues": [{{"key": "PROJ-1", "fields": {{"customfield_10002": {value}}}}}]}}"#);
    let server = jira(field_list(), ResponseTemplate::new(200).set_body_string(body)).await;
    let entries = [entry("flagged", "Flagged")];
    let loaded = client(&server.uri())
        .load(&keys(&["PROJ-1"]), &entries, None)
        .await
        .unwrap();
    assert_eq!(pairs(&loaded.issues[0].fields), [("flagged", "")]);
    assert_eq!(
        loaded.field_problems,
        ["flagged (variable FIELDS): the value is nested too deeply"]
    );
}

#[tokio::test]
async fn a_listed_field_without_an_id_does_not_hide_the_others() {
    let list = json!([
        {"id": null, "name": "Odd"},
        {"name": "Flagged"},
        {"id": "customfield_10002", "name": "Flagged"},
    ]);
    let server = jira(json_answer(list), ticket(&json!({"customfield_10002": "Yes"}))).await;
    let entries = [entry("flagged", "Flagged"), entry("odd", "Odd")];
    let loaded = client(&server.uri())
        .load(&keys(&["PROJ-1"]), &entries, None)
        .await
        .unwrap();
    assert_eq!(pairs(&loaded.issues[0].fields), [("flagged", "Yes"), ("odd", "")]);
    assert_eq!(
        loaded.field_problems,
        ["odd (variable FIELDS): Jira has no field with the ID or the name \"Odd\""]
    );
}

#[test]
fn a_problem_is_one_line_also_when_the_alias_has_a_line_break() {
    let entries = [entry("a\nb", "Flagged")];
    let (_, problems) = Fields::new(&entries).into_parts();
    assert!(problems[0].starts_with(r"a\nb (variable FIELDS): "), "{problems:?}");
}

#[tokio::test]
async fn the_list_of_fields_is_read_once_for_many_requests() {
    let server = jira(field_list(), json_answer(json!({"issues": []}))).await;
    let many = (0..51).map(|number| format!("X-{number}")).collect();
    client(&server.uri())
        .load(&many, &[entry("flagged", "Flagged")], None)
        .await
        .unwrap();
    assert_eq!(sent(&server, "jql").await.len(), 2);
    assert_eq!(list_requests(&server).await, 1);
}

#[tokio::test]
async fn the_list_of_fields_is_not_read_without_a_usable_field() {
    let server = jira(field_list(), ticket(&json!({}))).await;
    for entries in [vec![], vec![entry("Bad", "Flagged")]] {
        let loaded = client(&server.uri())
            .load(&keys(&["PROJ-1"]), &entries, None)
            .await
            .unwrap();
        assert_eq!(pairs(&loaded.issues[0].fields), []);
    }
    assert_eq!(list_requests(&server).await, 0);
}

#[tokio::test]
async fn without_tickets_the_aliases_are_checked_and_nothing_is_sent() {
    let server = jira(field_list(), ticket(&json!({}))).await;
    let entries = [entry("flagged", "Flagged"), entry("Bad", "Flagged")];
    let loaded = client(&server.uri()).load(&keys(&[]), &entries, None).await.unwrap();
    assert_eq!(loaded.aliases, ["flagged"]);
    assert_eq!(loaded.field_problems.len(), 1);
    assert_eq!(server.received_requests().await.unwrap().len(), 0);
}

#[tokio::test]
async fn a_failed_list_of_fields_makes_every_field_blank_and_does_not_stop_the_run() {
    for (list, expected) in [
        (
            ResponseTemplate::new(403),
            "flagged (variable FIELDS): shipnotes could not get the list of Jira fields: Jira API request failed with \
             status 403 Forbidden",
        ),
        (json_answer(json!({})), "did not answer as the Jira API does"),
    ] {
        let server = jira(list, ticket(&json!({"summary": "Login"}))).await;
        let entries = [entry("flagged", "Flagged"), entry("team", "customfield_10100")];
        let loaded = client(&server.uri())
            .load(&keys(&["PROJ-1"]), &entries, None)
            .await
            .unwrap();
        assert_eq!(loaded.issues[0].title, "Login");
        assert_eq!(pairs(&loaded.issues[0].fields), [("flagged", ""), ("team", "")]);
        assert_eq!(loaded.field_problems.len(), 2);
        assert!(
            loaded.field_problems[0].contains(expected),
            "{:?}",
            loaded.field_problems
        );
        assert!(!loaded.field_problems[0].contains('\n'), "{:?}", loaded.field_problems);
    }
}

#[tokio::test]
async fn a_failed_search_still_stops_the_run() {
    let server = jira(ResponseTemplate::new(401), ResponseTemplate::new(401)).await;
    let entries = [entry("flagged", "Flagged")];
    let error = client(&server.uri())
        .load(&keys(&["PROJ-1"]), &entries, None)
        .await
        .unwrap_err();
    assert!(error.to_string().contains("Issue keys requested: PROJ-1"), "{error}");
}

#[tokio::test]
async fn the_values_from_jira_reach_the_notes() {
    let search = ticket(&json!({"customfield_10002": [{"value": "Impediment"}], "customfield_10300": 3.0}));
    let server = jira(field_list(), search).await;
    let patterns = TicketPatterns {
        subject: regex::Regex::new("[A-Z]+-[0-9]+").unwrap(),
        body: None,
    };
    let commits = ["PROJ-1 login", "PROJ-2 not in Jira"].map(|topic| Commit {
        hash: topic.to_owned(),
        authors: Vec::new(),
        topic: topic.to_owned(),
        message: topic.to_owned(),
        shipped_evidence: Vec::new(),
    });
    let entries = [entry("points", "Criteria"), entry("flagged", "Flagged")];
    let loaded = client(&server.uri())
        .load(&patterns.keys_of_all(&commits), &entries, None)
        .await
        .unwrap();
    let settings = Settings {
        generated_at: String::new(),
        repository_url: None,
        run: serde_json::from_value(json!({
            "range_start": {"ref": "v1", "hash": "", "source": "argument"},
            "range_end": {"ref": "HEAD", "hash": ""},
            "shipped_ref": {"ref": "", "source": "none"},
            "remote": "",
            "jira_filter_jql": "",
        }))
        .unwrap(),
        groups: Vec::new(),
        rules: Vec::new(),
        fail_on: Vec::new(),
    };
    let jira = Jira {
        patterns,
        projects: Vec::new(),
        fields: loaded.aliases,
        site: server.uri().parse().unwrap(),
        issues: loaded.issues,
        filter_keys: None,
    };
    let notes = notes::build(&commits, &settings, Some(&jira));
    assert_eq!(notes.ticket_fields_order, ["points", "flagged"]);
    assert_eq!(
        pairs(&notes.tickets["PROJ-1"].fields),
        [("flagged", "Impediment"), ("points", "3")]
    );
    assert_eq!(
        pairs(&notes.tickets["PROJ-2"].fields),
        [("flagged", ""), ("points", "")]
    );
}
