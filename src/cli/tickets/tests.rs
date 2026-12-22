use std::fs;

use serde_json::{Value, json};
use tempfile::TempDir;
use url::Url;
use wiremock::matchers::query_param;
use wiremock::{Mock, MockServer, ResponseTemplate};

use super::*;
use crate::config::{Environment, Layers};
use crate::notes::Settings;
use crate::render;

const TESTDATA: &str = concat!(env!("CARGO_MANIFEST_DIR"), "/testdata");

/// The config behind the case `jira_filter_missing`, where `FE-50` is no ticket: the pattern takes only one digit.
const CONFIG: &str = r#"
groups = [{ name = "Ready" }, { name = "Outside release" }]
routing = [
  { ticket_filter_match = true, actions = [{ add_group = "Ready" }] },
  { not = { ticket_filter_match = true }, actions = [{ add_group = "Outside release" }] },
]
[jira]
enabled = true
email = "ci@example.com"
token = "t"
commit_subject_regex = '/\b(?:fe|ops)-[0-9]\b/i'
projects = [{ FE = "Frontend" }]
filter.jql = "fixVersion = 1.2.0"
"#;

fn commit(digit: &str, message: &str, authors: &[&str]) -> Commit {
    Commit {
        hash: format!("{}{}", digit.repeat(7), "b".repeat(33)),
        authors: authors.iter().map(|&author| author.to_owned()).collect(),
        topic: message.lines().next().unwrap().to_owned(),
        message: message.to_owned(),
        shipped_evidence: Vec::new(),
    }
}

#[tokio::test]
async fn commits_and_the_answers_of_jira_become_the_golden_notes() {
    let server = MockServer::start().await;
    for (jql, issues) in [
        (
            r#"key IN ("FE-1","OPS-2")"#,
            json!([{ "key": "FE-1", "fields": {
                "summary": "Add login",
                "status": { "name": "Done" },
                "created": "2026-12-01T09:00:00.000+0000",
                "project": { "key": "FE", "name": "Name in Jira" },
            }}]),
        ),
        (
            "fixVersion = 1.2.0",
            json!([{ "key": "FE-9" }, { "key": "OPS-2" }, { "key": "FE-1" }]),
        ),
        (
            r#"key IN ("FE-9")"#,
            json!([{ "key": "FE-9", "fields": {
                "summary": "Document the API",
                "status": { "name": "In Progress" },
                "created": "2026-11-20T08:30:00.000+0200",
                "project": { "key": "FE", "name": "Name in Jira" },
            }}]),
        ),
    ] {
        Mock::given(query_param("jql", jql))
            .respond_with(ResponseTemplate::new(200).set_body_json(json!({ "issues": issues })))
            .expect(1)
            .mount(&server)
            .await;
    }
    let dir = TempDir::new().unwrap();
    fs::write(dir.path().join(".shipnotes.toml"), CONFIG).unwrap();
    let environment = Environment::from([("SHIPNOTES_JIRA_BASE_URL".to_owned(), server.uri())]);
    let config = Layers::read(dir.path()).unwrap().finalize(&environment, &[]).unwrap();
    let commits = [
        commit("1", "fe-1: add login (#7)", &["Jane Smith"]),
        commit(
            "2",
            "OPS-2 FE-1: tune pool\n\nCo-authored-by: Bob <bob@acme.com>",
            &["Jane Smith", "Bob"],
        ),
        commit("3", "FE-50: unrelated tweak", &["Bob"]),
    ];
    let mut messages = Vec::new();

    let mut jira = load(&config.jira, &commits, &mut Console::new(&mut messages, false))
        .await
        .unwrap()
        .unwrap();

    let messages = String::from_utf8(messages).unwrap();
    assert!(messages.contains("did not return these tickets"), "{messages}");
    assert!(messages.ends_with("cannot see them: OPS-2\n"), "{messages}");
    // The links in the golden file go to a real site.
    jira.site = Url::parse("https://acme.atlassian.net").unwrap();
    let case = fs::read_to_string(format!("{TESTDATA}/cases/jira_filter_missing.json")).unwrap();
    let case: Value = serde_json::from_str(&case).unwrap();
    let settings = Settings {
        generated_at: "2026-12-08T10:30:00Z".to_owned(),
        repository_url: Some("https://github.com/acme/widgets".to_owned()),
        run: serde_json::from_value(case["notes"]["run"].clone()).unwrap(),
        groups: config.groups.into_iter().map(|group| group.name).collect(),
        rules: config.routing,
        fail_on: Vec::new(),
    };
    let notes = notes::build(&commits, &settings, Some(&jira));
    let golden = |name: &str| fs::read_to_string(format!("{TESTDATA}/golden/{name}")).unwrap();
    let schema_url = "https://example.com/shipnotes-output.schema.json";
    assert_eq!(
        render::json::render(&notes, schema_url).unwrap(),
        golden("jira_filter_missing.json.golden")
    );
    assert_eq!(
        render::markdown::render(&config.markdown.template, &notes, schema_url).unwrap(),
        golden("jira_filter_missing.golden")
    );
}
