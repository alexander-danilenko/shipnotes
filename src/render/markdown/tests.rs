//! The built-in template against the golden files of the Go version, and what a user's template can and cannot do.

use std::fs;
use std::path::Path;

use minijinja::Value;
use serde_json::Value as Json;

use super::*;
use crate::config::{self, Layers};

/// The schema URL in the golden files.
const SCHEMA_URL: &str = "https://example.com/shipnotes-output.schema.json";

/// Reads a file in `testdata`.
fn testdata(path: &str) -> String {
    fs::read_to_string(Path::new(env!("CARGO_MANIFEST_DIR")).join("testdata").join(path)).unwrap()
}

/// Reads the notes of the fixture `name`.
fn case(name: &str) -> ReleaseNotes {
    let mut case: Json = serde_json::from_str(&testdata(&format!("cases/{name}.json"))).unwrap();
    serde_json::from_value(case["notes"].take()).unwrap()
}

/// Reads every fixture, as pairs of name and notes.
fn cases() -> Vec<(String, ReleaseNotes)> {
    let folder = Path::new(env!("CARGO_MANIFEST_DIR")).join("testdata/cases");
    let names = fs::read_dir(folder).unwrap().map(|entry| {
        let path = entry.unwrap().path();
        path.file_stem().unwrap().to_str().unwrap().to_owned()
    });
    let cases: Vec<_> = names.map(|name| (name.clone(), case(&name))).collect();
    assert!(cases.len() >= 12, "a case is missing");
    cases
}

/// Returns the template of the default config.
fn built_in_template() -> String {
    let folder = tempfile::tempdir().unwrap();
    let layers = Layers::read(folder.path()).ok().unwrap();
    layers
        .finalize(&config::Environment::new(), &[])
        .unwrap()
        .markdown
        .template
}

/// Renders the fixture `name`. The error is its message.
fn render_case(template: &str, name: &str) -> Result<String, String> {
    render(template, &case(name), SCHEMA_URL).map_err(|error| error.to_string())
}

#[test]
fn the_built_in_template_renders_every_case_to_its_golden_file_byte_for_byte() {
    let template = built_in_template();
    for (name, notes) in cases() {
        let output = render(&template, &notes, SCHEMA_URL).unwrap();

        assert_eq!(output, testdata(&format!("golden/{name}.golden")), "{name}");
    }
}

#[test]
fn a_document_of_shipnotes_1_0_renders_to_the_same_markdown() {
    /// Deletes the keys that 1.0 did not write, because 1.1 added them.
    fn make_older(value: &mut Json) {
        match value {
            Json::Object(values) => {
                for key in [
                    "run",
                    "skipped_commits",
                    "skipped_commits_order",
                    "rules",
                    "rules_order",
                    "ticket_fields_order",
                    "gate_failures",
                    "tags",
                    "routed_by",
                    "already_shipped",
                    "shipped_evidence",
                    "fields",
                ] {
                    values.remove(key);
                }
                values.values_mut().for_each(make_older);
            }
            Json::Array(values) => values.iter_mut().for_each(make_older),
            _ => {}
        }
    }
    let template = built_in_template();
    for (name, mut expected) in cases() {
        let mut document: Json = serde_json::from_str(&testdata(&format!("golden/{name}.json.golden"))).unwrap();
        make_older(&mut document);

        let notes = json::read(&document.to_string()).unwrap();

        for commit in expected.commits.values_mut() {
            commit.tags.clear();
        }
        let render = |notes| render(&template, notes, SCHEMA_URL).unwrap();
        assert_eq!(render(&notes), render(&expected), "{name}");
    }
}

#[test]
fn the_built_in_template_writes_only_the_heading_when_there_are_no_commits() {
    let mut notes = case("no_groups");
    notes.ungrouped.clear();

    assert_eq!(
        render(&built_in_template(), &notes, SCHEMA_URL).unwrap(),
        "## Changelog\n"
    );
}

#[test]
fn a_template_reads_exactly_the_json_output() {
    for (name, notes) in cases() {
        let context = Value::from(Serde(json::document(&notes, SCHEMA_URL)));

        let output: Json = serde_json::from_str(&json::render(&notes, SCHEMA_URL).unwrap()).unwrap();
        assert_eq!(serde_json::to_value(&context).unwrap(), output, "{name}");
    }
}

#[test]
fn a_template_reads_keys_numbers_links_and_ticket_fields() {
    let cases = [
        (
            "multi_group",
            "{{ groups_order[0] }}: {{ commits[groups[groups_order[0]].commits[0]].topic }}",
            "Fixes: fix: retry uploads",
        ),
        (
            "jira_filter_missing",
            "{% set commit = commits[commits_order[0]] %}#{{ commit.pull_requests[0].number }} {{ commit.url }}",
            "#7 https://github.com/acme/widgets/commit/1111111bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb",
        ),
        (
            "ticket_fields",
            "{% for ticket_key in tickets_order %}{% set ticket = tickets[ticket_key] %}{{ ticket.key }}\
            {% if ticket.fields.flagged %} 🚩{% endif %} ({{ ticket.fields.fix_versions }}) {% endfor %}",
            "PROJ-1 🚩 (1.2.0) PROJ-2 (1.2.0, 1.2.1) PROJ-9 () ",
        ),
    ];
    for (name, template, expected) in cases {
        assert_eq!(render_case(template, name).unwrap(), expected);
    }
}

#[test]
fn tags_keep_the_whitespace_around_them_and_the_final_newline_stays() {
    let template = "a\n  {% if true %}\nb\n  {%- endif %}\n\n";

    assert_eq!(render_case(template, "no_groups").unwrap(), "a\n  \nb\n\n");
}

#[test]
fn a_commit_text_is_neither_template_code_nor_escaped() {
    let topic = r#"fix: {{ commits }} {% if x %} {# y #} <b> & "q""#;
    let mut notes = case("no_groups");
    for commit in notes.commits.values_mut() {
        topic.clone_into(&mut commit.topic);
    }

    let output = render(&built_in_template(), &notes, SCHEMA_URL).unwrap();

    assert_eq!(output.matches(topic).count(), notes.commits.len());
}

#[test]
fn an_error_names_the_line_and_what_is_wrong() {
    let cases = [
        ("\n{{ comits }}", "2: undefined value: `comits` is undefined"),
        (
            "\n\n{% if run.shiped_ref %}{% endif %}",
            "3: undefined value: `run.shiped_ref` is undefined",
        ),
        (
            "{% macro line(commit) %}\n{{ commit.tpic }}{% endmacro %}\n{{ line(commits[commits_order[0]]) }}",
            "2: undefined value: `commit.tpic` is undefined",
        ),
        (
            "{{ commits_order | shout }}",
            "1: unknown filter: filter shout is unknown",
        ),
        ("{{ generated_at | replace }}", "1: missing argument"),
        (
            "{% for x in 1 %}{% endfor %}",
            "1: invalid operation: number is not iterable",
        ),
    ];
    for (template, expected) in cases {
        assert!(check(template).is_ok(), "{template}");
        assert_eq!(
            render_case(template, "no_groups").unwrap_err(),
            format!("template line {expected}")
        );
    }
}

#[test]
fn a_template_cannot_load_another_one() {
    for statement in ["include", "import", "extends"] {
        assert_eq!(
            check(&format!("{{% {statement} '/etc/hosts' %}}"))
                .unwrap_err()
                .to_string(),
            format!("template line 1: syntax error: unknown statement {statement}")
        );
    }
}

#[test]
fn a_go_template_is_not_valid_and_the_message_names_minijinja() {
    let cases = [
        ("\n{{ .commits }}", "2: syntax error: unexpected `.`"),
        ("{{.commits}}", "1: syntax error: unexpected `.`"),
        ("{ {% set x = 1 %}{{ .commits }}", "1: syntax error: unexpected `.`"),
        ("{{- $commit.topic -}}", "1: syntax error: unexpected character"),
        ("{{- /* Notes */ -}}", "1: syntax error: unexpected `/`"),
        (
            "{{ range $commit_hash := .commits_order }}{{ end }}",
            "1: syntax error: unexpected character",
        ),
        ("{{ index (.commits_order) 0 }}", "1: syntax error: unexpected `.`"),
        (
            "{{ template \"commit line\" . }}",
            "1: syntax error: unexpected string, expected end of variable block",
        ),
        // The tag that fails does not look like Go, but another one does.
        (
            "{{ define \"commit line\" }}\n{{ .topic }}{{ end }}",
            "1: syntax error: unexpected string, expected end of variable block",
        ),
        // Each `{{ }}` of these two is valid minijinja, so the line is that of the first one that looks like Go.
        ("# Notes\n{{ range .commits_order }}x{{ end }}", "2: syntax error"),
        ("{# {{ .x }} #}\n\n{{ if .ungrouped }}\nx\n{{ end }}", "3: syntax error"),
    ];
    for (template, expected) in cases {
        assert_eq!(
            check(template).unwrap_err().to_string(),
            format!("template line {expected}{GO_HINT}"),
            "{template}"
        );
    }
}

#[test]
fn a_go_template_that_only_fails_at_the_end_still_gets_the_explanation() {
    let error = render_case("{{ len .commits_order }} commits", "no_groups").unwrap_err();

    assert_eq!(
        error,
        format!("template line 1: undefined value: `len` is undefined{GO_HINT}")
    );
}

#[test]
fn a_valid_template_is_never_taken_for_a_go_template() {
    for template in [
        "{{- commits_order | length -}}",
        "{{ run .range_end }}",
        "{# was {{ range .commits }} {{ end }} #}",
        "{% raw %}{{ range .commits }}{{ end }}{% endraw %}",
        "$5 .x {{ 'costs $5 or .5' }}",
        "{% set end = 1 %}{{ run .range_end }}{{ end }}",
    ] {
        assert!(check(template).is_ok(), "{template}");
        assert!(render_case(template, "no_groups").is_ok(), "{template}");
    }
}

#[test]
fn a_typo_beside_go_text_that_is_not_code_gets_no_go_explanation() {
    for go_text in [
        "{# old: {{ .commits }} #}",
        "{#- { {% {{ .commits }} -#}",
        "{% raw %}{{ .commits }}{% endraw %}",
        "{%- raw -%}{% x %}{{ .commits }}{%- endraw -%}",
        "{% set old = '{{ .commits }}' %}",
    ] {
        let error = render_case(&format!("{go_text}\n{{{{ comits }}}}"), "no_groups").unwrap_err();
        assert_eq!(
            error, "template line 2: undefined value: `comits` is undefined",
            "{go_text}"
        );
    }
}

#[test]
fn a_broken_minijinja_template_is_not_called_a_go_template() {
    for template in [
        "{{ commits_order",
        "{% if ungrouped %}",
        "{{ end }}{% endfor %}",
        "{{ 'a .b $c' ~ }}",
        "{{ if ungrouped }}",
        "{{ 3 / }} costs $5",
    ] {
        let error = check(template).unwrap_err().to_string();
        assert!(!error.contains("Go"), "{template}: {error}");
    }
    let error = render_case("{{ end }}", "no_groups").unwrap_err();
    assert_eq!(error, "template line 1: undefined value: `end` is undefined");
}
