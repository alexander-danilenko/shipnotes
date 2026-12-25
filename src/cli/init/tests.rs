//! What each template does with commits, and that its Markdown is that of its golden file.

use std::fs;
use std::path::Path;

use serde_json::Value;

use super::*;
use crate::commit::Commit;
use crate::config::{Config, Layers};
use crate::notes::TicketPatterns;
use crate::notes::model::ReleaseNotes;
use crate::render::markdown;
use crate::routing::{self, classify};

/// Loads the config that `init` writes for a template, with the Jira account in the environment.
fn load(template: Template) -> Config {
    let dir = tempfile::tempdir().unwrap();
    fs::write(dir.path().join(".shipnotes.yml"), template.config("2.0.0")).unwrap();
    let environment = [
        ("HOME", "/nonexistent"),
        ("USERPROFILE", "/nonexistent"),
        ("SHIPNOTES_JIRA_EMAIL", "me@acme.com"),
        ("SHIPNOTES_JIRA_TOKEN", "s3cret"),
    ];
    let environment = environment.map(|(name, value)| (name.to_owned(), value.to_owned()));
    let layers = Layers::read(dir.path()).unwrap_or_else(|error| panic!("{template:?}: {error}"));
    layers.finalize(&environment.into(), &[]).unwrap()
}

/// Returns the name of a template on the command line.
fn name(template: Template) -> String {
    template.to_possible_value().unwrap().get_name().to_owned()
}

#[test]
fn every_template_file_is_offered_but_not_the_default() {
    let folder = Path::new(env!("CARGO_MANIFEST_DIR")).join("templates");
    let mut files: Vec<String> = fs::read_dir(folder)
        .unwrap()
        .filter_map(|entry| Some(entry.unwrap().file_name().to_str()?.strip_suffix(".yml")?.to_owned()))
        .filter(|name| name != "default")
        .collect();
    files.sort();

    let mut offered: Vec<String> = Template::value_variants().iter().copied().map(name).collect();
    offered.sort();
    assert_eq!(offered, files);
    for template in Template::value_variants() {
        let title = format!("\n# The template \"{}\": ", name(*template));
        assert!(template.config("2.0.0").contains(&title), "{title}");
    }
}

#[test]
fn the_links_name_the_tag_of_a_release_and_the_main_branch_for_a_development_version() {
    for (version, git_ref) in [("2.1.0", "v2.1.0"), ("2.1.0-dev", "master")] {
        for template in Template::value_variants() {
            let config = template.config(version);

            let schema = format!(
                "# yaml-language-server: $schema=https://raw.githubusercontent.com/alexander-danilenko/shipnotes/\
                {git_ref}/schema/\
                shipnotes.schema.json\n"
            );
            assert!(config.starts_with(&schema), "{config}");
            let defaults = format!("/alexander-danilenko/shipnotes/blob/{git_ref}/templates/default.yml\n");
            assert!(config.contains(&defaults), "{config}");
        }
    }
}

#[test]
fn every_template_renders_its_golden_file_byte_for_byte() {
    let testdata = Path::new(env!("CARGO_MANIFEST_DIR")).join("testdata");
    let case = fs::read_to_string(testdata.join("cases/tickets_across_groups.json")).unwrap();
    let mut case: Value = serde_json::from_str(&case).unwrap();
    let notes: ReleaseNotes = serde_json::from_value(case["notes"].take()).unwrap();
    for template in Template::value_variants() {
        let output = markdown::render(&load(*template).markdown.template, &notes, "").unwrap();

        let golden = testdata.join(format!("golden/template_{}.golden", name(*template)));
        assert_eq!(output, fs::read_to_string(golden).unwrap(), "{template:?}");
    }
}

#[test]
fn the_conventional_templates_group_commits_by_type() {
    let cases: [(&str, &str, &[&str]); 9] = [
        ("feat: add login", "", &["Features"]),
        ("fix(api): handle nil", "", &["Fixes"]),
        ("feat!: drop v1 flags", "", &["Breaking Changes", "Features"]),
        (
            "refactor: split cli",
            "refactor: split cli\n\nBREAKING CHANGE: new API",
            &["Breaking Changes", "Refactoring"],
        ),
        ("perf: cache", "", &["Performance"]),
        ("docs: explain", "", &["Documentation"]),
        ("ci: cache modules", "", &["Chores"]),
        ("Revert \"feat: add login\"", "", &["Reverts"]),
        ("update readme", "", &[]),
    ];
    for template in [Template::Conventional, Template::JiraConventional] {
        let rules = load(template).routing;
        for (subject, body, groups) in cases {
            let commit = routing::Commit {
                subject,
                body,
                ..Default::default()
            };
            let outcome = classify(&rules, &commit);
            assert_eq!((outcome.skipped, &*outcome.groups), (false, groups), "{subject}");
        }
        let merge = routing::Commit {
            subject: "Merge pull request #1 from x/y",
            ..Default::default()
        };
        assert!(classify(&rules, &merge).skipped);
    }
}

#[test]
fn the_jira_templates_put_a_ticket_outside_the_filter_in_its_own_group() {
    for (template, group) in [
        (Template::JiraSimple, "Changes"),
        (Template::JiraConventional, "Features"),
    ] {
        let rules = load(template).routing;
        for (in_filter, expected) in [(true, group), (false, "Outside Release")] {
            let ticket = routing::Ticket {
                in_filter,
                ..Default::default()
            };
            let commit = routing::Commit {
                subject: "feat: PROJ-1 add login",
                tickets: vec![ticket],
                ..Default::default()
            };
            assert_eq!(classify(&rules, &commit).groups, [expected], "{template:?}");
        }
    }
}

#[test]
fn the_jira_templates_find_the_ticket_key_where_their_commits_have_it() {
    for (template, topic, expected) in [
        (Template::JiraSimple, "PROJ-123 Fix the login page", Some("PROJ-123")),
        (Template::JiraSimple, "Fix PROJ-123", None),
        (
            Template::JiraConventional,
            "feat(PROJ-123): add login",
            Some("PROJ-123"),
        ),
        (Template::JiraConventional, "fix: PROJ-7 nil check", Some("PROJ-7")),
        (Template::JiraConventional, "fix: utf-8 encoding", None),
    ] {
        let jira = load(template).jira;
        let patterns = TicketPatterns {
            subject: jira.commit_subject_regex.unwrap(),
            body: jira.commit_body_regex,
        };
        let commit = Commit {
            hash: String::new(),
            authors: Vec::new(),
            topic: topic.to_owned(),
            message: topic.to_owned(),
            shipped_evidence: Vec::new(),
        };
        let keys = patterns.keys_of_all(&[commit]);
        assert_eq!(
            keys.iter().map(String::as_str).collect::<Vec<_>>(),
            Vec::from_iter(expected)
        );
    }
}
