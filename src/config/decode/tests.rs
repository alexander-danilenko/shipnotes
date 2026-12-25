//! Every rule that a value must follow.

use super::*;
use crate::config::Source;
use crate::config::schema::{Kind, keys};
use crate::config::tests::{JIRA, load, load_main, problems_in_main};
use crate::routing::{Action, Commit, Ticket};

#[test]
fn the_decoder_knows_every_key_of_the_schema() {
    for (key, kind) in keys() {
        let source = Source::Default { line: 1 };
        let value = match kind {
            Kind::String => Value::String("/x/".to_owned()),
            Kind::Bool => Value::Bool(true),
            Kind::List => Value::List(Vec::new()),
        };
        let mut tree = Node::parse(
            "markdown: {template: x}",
            |line| Source::Default { line },
            &mut Vec::new(),
        )
        .unwrap();
        tree.merge(Node { value, source }.nested_under(&key));

        let result = decode(&tree, Gate::Main, Vec::new());

        assert!(result.is_ok(), "{key}: {}", result.unwrap_err());
    }
}

/// Checks the one problem that each line of a main file gives at the first gate.
fn assert_problems(cases: &[(&str, &str)]) {
    for (line, problem) in cases {
        assert_eq!(
            problems_in_main(&format!("\n{line}")),
            (Gate::Main, vec![format!("line 2: {problem}")]),
            "{line}"
        );
    }
}

#[test]
fn a_value_of_the_wrong_type_is_a_problem() {
    let regex = "must be one regex, such as '/^fix/i'";
    assert_problems(&[
        ("jira: 1", "jira: must be a map"),
        ("jira: {filter: 'x'}", "jira.filter: must be a map"),
        ("groups: 'x'", "groups: must be a list"),
        ("groups: ['x']", "groups[0]: must be a map"),
        ("git: {last_ref: [v1]}", "git.last_ref: must be a string"),
        ("env_files: [{a: b}]", "env_files[0]: must be a string"),
        (
            "jira: {enabled: 'true'}",
            "jira.enabled: must be true or false, without quotes",
        ),
        (
            "jira: {commit_body_regex: [1]}",
            &format!("jira.commit_body_regex: {regex}"),
        ),
    ]);
}

#[test]
fn an_unknown_key_is_a_problem() {
    assert_problems(&[
        ("jira: {enabeld: true}", "jira.enabeld: unknown key"),
        ("group: []", "group: unknown key"),
        ("jira: {filter: {apply: true}}", "jira.filter.apply: unknown key"),
        ("git: {<<: {remote: a}}", "git.<<: unknown key"),
        ("12: x", "12: unknown key"),
    ]);
}

#[test]
fn a_value_that_is_missing_or_not_allowed_is_a_problem() {
    let project = "must be a map with one entry: `KEY: Name`";
    let field = "must be a map with one entry: `alias: field`";
    assert_problems(&[
        ("groups: [{}]", "groups[0].name: is required: a group needs a name"),
        (
            "groups: [{name: ''}]",
            "groups[0].name: is required: a group needs a name",
        ),
        (
            "preprocessors: ['github_links']",
            "preprocessors[0]: must be `github_markdown_links` or `jira_markdown_links`",
        ),
        (
            "fail_on: ['mismatch']",
            "fail_on[0]: must be `missing_tickets` or `ungrouped`",
        ),
        ("jira: {projects: ['FE']}", &format!("jira.projects[0]: {project}")),
        (
            "jira: {projects: [{A: 'a', B: 'b'}]}",
            &format!("jira.projects[0]: {project}"),
        ),
        (
            "jira: {projects: [{A: ['a']}]}",
            &format!("jira.projects[0]: {project}"),
        ),
        ("jira: {fields: ['flagged']}", &format!("jira.fields[0]: {field}")),
        (
            "markdown: {template: ''}",
            "markdown.template: must not be empty. Remove the key to use the built-in template",
        ),
        (
            "jira: {commit_body_regex: 'x'}",
            "jira.commit_body_regex: must be written as /pattern/flags, for example /^fix/i",
        ),
        (
            r"jira: {commit_body_regex: '/\d(/'}",
            "jira.commit_body_regex: is not a valid regex: unclosed group",
        ),
    ]);
}

#[test]
fn a_rule_or_an_action_of_the_wrong_shape_is_a_problem() {
    let actions = "must be `skip`, `break`, `add_group: <name>`, `tag: <name>` or `fail: <reason>`";
    let name = "must have only lowercase letters, digits, _ and -, and start with a letter or a digit";
    assert_problems(&[
        ("routing: ['skip']", "routing[0]: must be a map"),
        (
            "routing: [{subject: '/a/'}]",
            "routing[0].actions: is required: a routing rule needs at least one action",
        ),
        (
            "routing: [{actions: []}]",
            "routing[0].actions: is required: a routing rule needs at least one action",
        ),
        ("routing: [{actions: 'skip'}]", "routing[0].actions: must be a list"),
        (
            "routing: [{actions: ['stop']}]",
            &format!("routing[0].actions[0]: {actions}"),
        ),
        (
            "routing: [{actions: ['fail']}]",
            &format!("routing[0].actions[0]: {actions}"),
        ),
        (
            "routing: [{actions: ['add_group']}]",
            &format!("routing[0].actions[0]: {actions}"),
        ),
        (
            "routing: [{actions: [{skip: 'x'}]}]",
            &format!("routing[0].actions[0]: {actions}"),
        ),
        (
            "routing: [{actions: [{skip: true}]}]",
            &format!("routing[0].actions[0]: {actions}"),
        ),
        (
            "routing: [{actions: [{tag: ['a']}]}]",
            &format!("routing[0].actions[0]: {actions}"),
        ),
        (
            "routing: [{actions: [{add_group: ' '}]}]",
            "routing[0].actions[0]: add_group needs a group name",
        ),
        (
            "routing: [{actions: [{fail: ''}]}]",
            "routing[0].actions[0]: fail needs a reason",
        ),
        (
            "routing: [{actions: [{tag: '<b>'}]}]",
            &format!("routing[0].actions[0]: {name}"),
        ),
        (
            "routing: [{actions: [{tag: ''}]}]",
            &format!("routing[0].actions[0]: {name}"),
        ),
        (
            "routing: [{actions: [{tag: 'UI'}]}]",
            &format!("routing[0].actions[0]: {name}"),
        ),
        (
            "routing: [{actions: [{tag: '-x'}]}]",
            &format!("routing[0].actions[0]: {name}"),
        ),
        (
            "routing: [{name: 'Deps', actions: ['skip']}]",
            &format!("routing[0].name: {name}"),
        ),
        (
            "routing: [{name: '_deps', actions: ['skip']}]",
            &format!("routing[0].name: {name}"),
        ),
        (
            "routing: [{name: ['deps'], actions: ['skip']}]",
            "routing[0].name: must be a string",
        ),
    ]);
}

#[test]
fn a_condition_of_the_wrong_shape_is_a_problem() {
    let regex = "must be one regex, such as '/^fix/i'";
    let conditions = "must be a list with at least one map of conditions";
    assert_problems(&[
        (
            "routing: [{subject: ['/a/', '/b/'], actions: ['skip']}]",
            &format!("routing[0].subject: {regex}"),
        ),
        (
            "routing: [{or: [], actions: ['skip']}]",
            &format!("routing[0].or: {conditions}"),
        ),
        (
            "routing: [{and: {subject: '/a/'}, actions: ['skip']}]",
            &format!("routing[0].and: {conditions}"),
        ),
        (
            "routing: [{or: ['x'], actions: ['skip']}]",
            "routing[0].or[0]: must be a map",
        ),
        (
            "routing: [{or: [{}], actions: ['skip']}]",
            "routing[0].or[0]: must have at least one condition",
        ),
        (
            "routing: [{not: {}, actions: ['skip']}]",
            "routing[0].not: must have at least one condition",
        ),
        (
            "routing: [{already_shipped: 'yes', actions: ['skip']}]",
            "routing[0].already_shipped: must be true or false, without quotes",
        ),
        (
            "routing: [{not: {or: [{subjet: '/a/'}]}, actions: ['skip']}]",
            "routing[0].not.or[0].subjet: unknown key",
        ),
        (
            "routing: [{or: [{actions: ['skip']}], actions: ['skip']}]",
            "routing[0].or[0].actions: unknown key",
        ),
    ]);
}

#[test]
fn a_regex_problem_does_not_repeat_the_regex() {
    for (literal, reason) in [
        ("/s3cret(?!x)/i", "uses lookahead or lookbehind"),
        ("/s3cret/q", "has unknown flag 'q'"),
        ("//", "has an empty pattern"),
        ("s3cret", "must be written as /pattern/flags"),
        ("/s3cret\\\"(/", "is not a valid regex: unclosed group"),
    ] {
        let (_, problems) = problems_in_main(&format!(
            "routing:\n  - actions: [skip]\n    or:\n      - subject: '{literal}'"
        ));

        assert_eq!(problems.len(), 1);
        let expected = format!("line 4: routing[0].or[0].subject: {reason}");
        assert!(problems[0].starts_with(&expected), "{}", problems[0]);
        assert!(!problems[0].contains("s3cret"));
    }
}

#[test]
fn a_backspace_in_a_regex_is_a_problem() {
    // Both formats read "\b" so, and the rule would never match.
    let expected = "routing[0].subject: has a backspace character, because \"\\b\" in double quotes means one. Put the \
        regex in single quotes";

    let (_, problems) = problems_in_main("routing:\n  - subject: \"/^feat\\b/i\"\n    actions: [skip]");
    assert_eq!(problems, [format!("line 2: {expected}")]);

    let error = load(&[], &[], &[r#"--routing=[{"subject":"/^feat\b/","actions":["skip"]}]"#]).unwrap_err();
    assert!(error.ends_with(&format!("flag --routing=: {expected}")), "{error}");
}

#[test]
fn a_number_a_date_or_a_word_without_quotes_is_a_string_where_the_key_wants_one() {
    let config = load_main(
        "
            env_files: [1, true]
            groups: [{name: 1.0, description: 2}, {name: no}]
            routing:
              - name: 12
                already_shipped: yes
                actions: [{add_group: 1.0}, {tag: 2024-01-02}, {fail: no}]
            jira:
              projects: [{FE: 12}, {12: true}]
              fields: [{sprint: 10002}]
            git: {remote: yes, last_ref: 0123456, shipped_ref: 1.20}
        ",
    )
    .unwrap();

    assert_eq!(config.env_files, ["1", "true"]);
    let names: Vec<_> = config.groups.iter().map(|group| group.name.as_str()).collect();
    assert_eq!(names, ["1.0", "no"]);
    assert_eq!(config.routing[0].id, "12");
    assert_eq!(
        config.routing[0].actions,
        [
            Action::AddGroup("1.0".to_owned()),
            Action::Tag("2024-01-02".to_owned()),
            Action::Fail("no".to_owned()),
        ]
    );
    assert_eq!(config.jira.projects[0].name, "12");
    assert_eq!(
        (&*config.jira.projects[1].key, &*config.jira.projects[1].name),
        ("12", "true")
    );
    assert_eq!(config.jira.fields[0].field, "10002");
    assert_eq!(config.git.remote.as_deref(), Some("yes"));
    assert_eq!(config.git.last_ref.as_deref(), Some("0123456"));
    assert_eq!(config.git.shipped_ref.as_deref(), Some("1.20"));
}

#[test]
fn an_alias_works_for_each_kind_of_value() {
    let config = load_main(
        "
            groups: [{name: &fixes Fixes}, &other {name: Other}, *other]
            routing:
              - subject: &fix /^fix/
                actions: &actions [&add {add_group: *fixes}, skip]
              - or: &conditions [{subject: *fix}]
                actions: *actions
              - or: *conditions
                actions: [*add]
        ",
    )
    .unwrap();

    assert_eq!(config.groups[2].name, "Other");
    let fix = Commit {
        subject: "fix: x",
        ..Commit::default()
    };
    for rule in config.routing {
        assert!(rule.when.holds(&fix));
        assert!(!rule.when.holds(&Commit::default()));
        assert_eq!(rule.actions[0], Action::AddGroup("Fixes".to_owned()));
    }
}

#[test]
fn every_problem_is_reported_in_the_order_of_the_lines() {
    let (_, problems) = problems_in_main(
        "preprocessors: [x]\nfail_on: [y]\nrouting:\n  - subject: '/(/'\n    actions: []\njira:\n  enabled: z",
    );

    let lines: Vec<_> = problems
        .iter()
        .map(|problem| problem.split(':').next().unwrap())
        .collect();
    assert_eq!(lines, ["line 1", "line 2", "line 4", "line 5", "line 7"]);
}

#[test]
fn a_rule_name_must_be_unique() {
    let rule = "  - name: deps\n    actions: [skip]\n";
    let main = format!("routing:\n{rule}");
    let expected = "routing[1].name: already names routing[0]. Each rule name must be unique";

    let (_, problems) = problems_in_main(&format!("{main}{rule}"));
    assert_eq!(problems, [format!("line 4: {expected}")]);

    let flag = r#"--routing+=[{"name":"deps","actions":["break"]}]"#;
    let error = load(&[(".shipnotes.yml", &main)], &[], &[flag]).unwrap_err();
    assert!(error.ends_with(&format!("\n  flag --routing+=: {expected}")));
}

#[test]
fn the_id_of_a_rule_is_its_name_or_its_place() {
    let config =
        load_main("routing: [{actions: [skip]}, {name: 0-deps_x, actions: [skip]}, {actions: [break]}]").unwrap();

    let ids: Vec<_> = config
        .routing
        .iter()
        .map(|rule| (rule.id.as_str(), rule.name.as_deref()))
        .collect();
    assert_eq!(
        ids,
        [
            ("routing[0]", None),
            ("0-deps_x", Some("0-deps_x")),
            ("routing[2]", None)
        ]
    );
}

#[test]
fn the_actions_keep_their_order_and_lose_the_space_around_a_value() {
    let config =
        load_main("routing: [{actions: [break, {add_group: ' Fixes '}, {tag: ' ui '}, {fail: ' no '}, skip]}]")
            .unwrap();

    assert_eq!(
        config.routing[0].actions,
        [
            Action::Break,
            Action::AddGroup("Fixes".to_owned()),
            Action::Tag("ui".to_owned()),
            Action::Fail("no".to_owned()),
            Action::Skip,
        ]
    );
}

#[test]
fn the_conditions_of_a_rule_must_all_hold() {
    let config = load_main(
        "
            routing:
              - actions: [skip]
                already_shipped: true
                not:
                  body: /wip/
                or:
                  - subject: /^fix/i
                  - subject: /^hotfix/i
                and:
                  - subject: /y/
                  - body: /y/
        ",
    )
    .unwrap();

    for (subject, body, already_shipped, expected) in [
        ("fix: y", "y", true, true),
        ("Hotfix: y", "y", true, true),
        ("fix: y", "y wip", true, false),
        ("fix: y", "y", false, false),
        ("feat: y", "y", true, false),
        ("fix: y", "", true, false),
        ("fix: x", "y", true, false),
    ] {
        let commit = Commit {
            subject,
            body,
            already_shipped,
            tickets: Vec::new(),
        };
        assert_eq!(config.routing[0].when.holds(&commit), expected, "{commit:?}");
    }
}

/// Rules, a preprocessor and a check that need Jira.
const NEEDS_JIRA: &str = "\
fail_on: [ungrouped, missing_tickets]
preprocessors: [jira_markdown_links]
routing:
- ticket_status_label: /^done/i
  actions: [break]
- not: {ticket_title: /hotfix/i}
  actions: [break]
- ticket_filter_match: false
  actions: [skip]
";

#[test]
fn what_needs_jira_is_a_problem_at_the_last_gate_when_jira_is_off() {
    let needs =
        |line, key, what| format!("line {line}: {key}: needs Jira. Set jira.enabled to true, or remove this {what}");

    assert_eq!(
        problems_in_main(NEEDS_JIRA),
        (
            Gate::Overrides,
            vec![
                needs(1, "fail_on[1]", "check"),
                needs(2, "preprocessors[0]", "preprocessor"),
                needs(4, "routing[0].ticket_status_label", "condition"),
                needs(6, "routing[1].not.ticket_title", "condition"),
                needs(8, "routing[2].ticket_filter_match", "condition"),
            ]
        )
    );
}

#[test]
fn what_needs_jira_is_valid_when_jira_is_on() {
    let config = load_main(&format!("{NEEDS_JIRA}{JIRA}  filter: {{jql: x}}")).unwrap();

    let commit = Commit {
        tickets: vec![Ticket::default()],
        ..Commit::default()
    };
    assert!(config.routing[2].when.holds(&commit));
}

#[test]
fn a_ticket_condition_needs_no_query_but_missing_tickets_does() {
    let rule = "routing: [{ticket_filter_match: false, actions: [skip]}]\n";
    assert!(load_main(&format!("{rule}{JIRA}  filter: {{jql: ''}}")).is_ok());
    assert!(load_main(&format!("fail_on: [ungrouped]\n{JIRA}")).is_ok());

    let (gate, problems) = problems_in_main(&format!("fail_on: [missing_tickets]\n{JIRA}"));
    assert_eq!(gate, Gate::Overrides);
    let expected = ["line 1: fail_on[0]: needs jira.filter.jql, the query that names the tickets of the release"];
    assert_eq!(problems, expected);

    // A blank query is no query.
    let (_, problems) = problems_in_main(&format!("fail_on: [missing_tickets]\n{JIRA}  filter: {{jql: ' '}}"));
    assert_eq!(problems, expected);
}

#[test]
fn an_enabled_jira_requires_its_values_and_points_at_what_enabled_it() {
    let main = [(".shipnotes.yml", "jira:\n  commit_subject_regex: ''")];

    let error = load(&main, &[("SHIPNOTES_JIRA_ENABLED", "true")], &[]).unwrap_err();

    let lines: Vec<_> = error.lines().skip(1).map(str::trim).collect();
    let source = "variable SHIPNOTES_JIRA_ENABLED: ";
    assert_eq!(
        lines,
        [
            ".shipnotes.yml line 2: jira.commit_subject_regex: is required when jira.enabled is true".to_owned(),
            format!(
                "{source}jira.base_url: must be an http or https URL, such as https://acme.atlassian.net, \
                when jira.enabled is true"
            ),
            format!("{source}jira.email: must be one email address when jira.enabled is true"),
            format!("{source}jira.token: is required when jira.enabled is true"),
        ]
    );
}

#[test]
fn the_site_must_be_a_web_url() {
    for url in [
        "https://acme.atlassian.net",
        "http://localhost:8080/jira",
        "HTTPS://acme.net",
    ] {
        assert!(is_web_url(url), "{url}");
    }
    for url in [
        "acme.atlassian.net",
        "ftp://acme.net",
        "https://",
        "https:acme.net",
        "https:///acme.net",
        r"https://\acme.net",
        "https://a b",
        "https://a:b",
    ] {
        assert!(!is_web_url(url), "{url}");
    }
}

#[test]
fn the_email_must_be_one_plain_address() {
    for email in ["me@acme.com", "me+jira@localhost"] {
        assert!(is_email(email), "{email}");
    }
    for email in [
        "me",
        "@acme.com",
        "me@",
        "Me <me@acme.com>",
        "a@b.c,d@e.f",
        "a@b@c",
        "a b@c.d",
    ] {
        assert!(!is_email(email), "{email}");
    }
}
