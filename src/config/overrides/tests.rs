//! The override syntax, and how an override changes the tree.

use proptest::prelude::*;

use super::*;
use crate::config::tests::{environment, load};
use crate::config::{FailCheck, Preprocessor};
use crate::routing::{Action, Commit};

/// Reads a flag that must be an override.
fn flag(argument: &str) -> Override {
    Override::from_flag(argument).unwrap()
}

#[test]
fn a_flag_is_an_override_when_it_names_a_key_or_has_a_dot() {
    let expected = |key: &str, op, value: &str, source: &str| {
        Some(Override {
            key: key.to_owned(),
            op,
            value: Secret::new(value),
            source: Source::Flag(source.to_owned()),
        })
    };
    let cases = [
        (
            "--jira.filter.jql=a=b",
            expected("jira.filter.jql", Op::Replace, "a=b", "--jira.filter.jql="),
        ),
        ("--groups^=[]", expected("groups", Op::Prepend, "[]", "--groups^=")),
        ("--groups+=[]", expected("groups", Op::Append, "[]", "--groups+=")),
        ("--a.b=x", expected("a.b", Op::Replace, "x", "--a.b=")),
        ("--format=json", None),
        ("--jira=x", None),
        ("--jira.filter.jql", None),
        ("-jira.filter.jql=x", None),
        ("v1.2.0", None),
    ];
    for (argument, expected) in cases {
        assert_eq!(Override::from_flag(argument), expected, "{argument}");
    }
}

#[test]
fn an_override_does_not_show_its_value() {
    let debug = format!("{:?}", flag("--jira.token=s3cret"));

    assert!(debug.contains("jira.token"));
    assert!(!debug.contains("s3cret"));
}

#[test]
fn the_environment_gives_the_known_variables_in_a_fixed_order() {
    let variables = environment(&[
        ("SHIPNOTES_UNKNOWN_THING", "x"),
        ("SHIPNOTES_JIRA", "x"),
        ("SHIPNOTES_JIRA_FILTER_JQL", ""),
        ("SHIPNOTES_JIRA_COMMIT_SUBJECT_REGEX", "/^x/"),
        ("SHIPNOTES_GROUPS__APPEND", "[]"),
        ("SHIPNOTES_GROUPS__PREPEND", "[]"),
        ("SHIPNOTES_GROUPS", "[]"),
        ("GROUPS", "[]"),
    ]);

    let overrides: Vec<_> = from_environment(&variables)
        .into_iter()
        .map(|item| (item.key, item.op, item.source.to_string()))
        .collect();

    let expected = |key: &str, op, name: &str| (key.to_owned(), op, format!("variable {name}"));
    assert_eq!(
        overrides,
        [
            expected("groups", Op::Replace, "SHIPNOTES_GROUPS"),
            expected("groups", Op::Prepend, "SHIPNOTES_GROUPS__PREPEND"),
            expected("groups", Op::Append, "SHIPNOTES_GROUPS__APPEND"),
            expected(
                "jira.commit_subject_regex",
                Op::Replace,
                "SHIPNOTES_JIRA_COMMIT_SUBJECT_REGEX"
            ),
            expected("jira.filter.jql", Op::Replace, "SHIPNOTES_JIRA_FILTER_JQL"),
        ]
    );
}

#[test]
fn each_key_has_its_own_variable() {
    let keys = keys();
    let variables: std::collections::BTreeSet<_> = keys.keys().map(|key| variable(key)).collect();

    assert_eq!(variables.len(), keys.len());
}

#[test]
fn the_operators_change_the_list_of_rules() {
    let main = "[[routing]]\nsubject = '/^feat/'\nactions = ['break']\n\
        [[routing]]\nsubject = '/^fix/'\nactions = ['break']";
    let wip = r#"[{"subject":"/^wip/i","actions":["skip","break"]}]"#;
    for (sign, expected) in [
        ("^=", vec!["WIP: x", "feat: x", "fix: x"]),
        ("+=", vec!["feat: x", "fix: x", "WIP: x"]),
        ("=", vec!["WIP: x"]),
    ] {
        let config = load(&[(".shipnotes.toml", main)], &[], &[&format!("--routing{sign}{wip}")]).unwrap();

        assert_eq!(config.routing.len(), expected.len());
        for (rule, subject) in config.routing.iter().zip(expected) {
            let commit = Commit {
                subject,
                ..Commit::default()
            };
            assert!(rule.when.holds(&commit), "{sign} {subject}");
            if subject == "WIP: x" {
                assert_eq!(rule.actions, [Action::Skip, Action::Break]);
            }
        }
    }
}

#[test]
fn a_variable_can_add_to_a_list_that_no_file_sets() {
    let variables = [
        ("SHIPNOTES_GROUPS__APPEND", r#"[{"name":"Last"}]"#),
        ("SHIPNOTES_GROUPS__PREPEND", r#"[{"name":"First"}]"#),
    ];

    let config = load(&[], &variables, &[]).unwrap();

    let names: Vec<_> = config.groups.iter().map(|group| group.name.as_str()).collect();
    assert_eq!(names, ["First", "Last"]);
}

#[test]
fn the_type_of_the_key_decides_how_to_read_the_text() {
    let flags = [
        "--git.last_ref=1234567",
        "--github.repo=null",
        "--git.remote=true",
        "--jira.filter.jql=[1]",
        r#"--preprocessors+=["github_markdown_links"]"#,
        r#"--fail_on=["ungrouped"]"#,
        r#"--jira.projects=[{"FE":"Frontend"}]"#,
    ];

    let main = "jira.projects = [{ AB = 'Alpha' }, { CD = 'Delta' }]";
    let config = load(&[(".shipnotes.toml", main)], &[], &flags).unwrap();

    let projects = config.jira.projects.iter();
    let projects: Vec<_> = projects.map(|it| (it.key.as_str(), it.name.as_str())).collect();
    assert_eq!(projects, [("FE", "Frontend")]);
    assert_eq!(config.git.last_ref.as_deref(), Some("1234567"));
    assert_eq!(config.github.repo.as_deref(), Some("null"));
    assert_eq!(config.git.remote.as_deref(), Some("true"));
    assert_eq!(config.jira.filter.jql.as_deref(), Some("[1]"));
    assert_eq!(config.preprocessors, [Preprocessor::GithubMarkdownLinks]);
    assert_eq!(config.fail_on, [FailCheck::Ungrouped]);
}

#[test]
fn a_bool_is_true_or_false_in_any_case() {
    let read = |text: &str| value(&empty(), &flag(&format!("--jira.enabled={text}")), Some(Kind::Bool));

    for (text, expected) in [("true", true), ("TRUE", true), ("False", false), ("", false)] {
        assert!(read(text) == Ok(Value::Bool(expected)), "{text}");
    }
    for text in ["yes", "1", "\"true\""] {
        assert!(read(text) == Err("must be true or false".to_owned()), "{text}");
    }
}

/// A tree without values.
fn empty() -> Node {
    Node {
        value: Value::Table(std::collections::BTreeMap::new()),
        source: Source::Default { line: 1 },
    }
}

#[test]
fn an_override_that_does_not_apply_names_its_source_and_not_its_value() {
    let array = r#"must be a JSON array, such as ["a", "b"]"#;
    let cases = [
        ("--git.remote+=s3cret", "is not a list, so only = can set it"),
        ("--git.remote^=s3cret", "is not a list, so only = can set it"),
        ("--jira.enabled=s3cret", "must be true or false"),
        ("--groups=[s3cret", array),
        (r#"--groups={"name":"s3cret"}"#, array),
        ("--jira.filter.jqll=s3cret", "unknown key"),
        ("--jira.filter=s3cret", "unknown key"),
    ];
    for (argument, message) in cases {
        let item = flag(argument);
        let mut tree = empty();

        let problems = apply(&mut tree, [&item].into_iter());

        let expected = Problem {
            source: item.source.clone(),
            key: item.key.clone(),
            message: message.to_owned(),
        };
        assert_eq!(problems, [expected]);
        assert!(tree == empty(), "{argument} must not change the tree");
    }
}

#[test]
fn a_wrong_item_in_a_list_names_the_override() {
    let error = load(
        &[],
        &[],
        &[r#"--routing=[{"subjet":"/x/","actions":["skip", 1, null]}]"#],
    )
    .unwrap_err();

    assert!(error.contains("\n  flag --routing=: routing[0].subjet: unknown key"));
    assert!(error.contains("\n  flag --routing=: routing[0].actions[1]: must be \"skip\""));
    assert!(error.contains("\n  flag --routing=: routing[0].actions[2]: must be \"skip\""));
}

#[test]
fn a_key_that_an_object_repeats_is_a_problem_as_in_toml() {
    let rule = r#"[{"actions":["skip"],"or":[{"subject":"/^s3cret/","subject":"/^fix/"}]}]"#;

    let error = load(&[], &[], &[&format!("--routing={rule}")]).unwrap_err();

    assert!(
        error.ends_with("\n  flag --routing=: routing: duplicate key `subject` at line 1 column 59"),
        "{error}"
    );
    assert!(!error.contains("s3cret"));
}

proptest! {
    #[test]
    fn a_flag_gives_back_its_parts(
        key in proptest::sample::select(keys().into_keys().collect::<Vec<_>>()),
        (sign, op) in proptest::sample::select(vec![("=", Op::Replace), ("+=", Op::Append), ("^=", Op::Prepend)]),
        text in any::<String>(),
    ) {
        let item = flag(&format!("--{key}{sign}{text}"));

        prop_assert_eq!(item.value.expose(), &text);
        prop_assert_eq!((item.key, item.op), (key, op));
    }

    #[test]
    fn any_argument_can_be_read(argument in "-{0,2}[a-z.+^=]{0,12}.{0,4}") {
        if let Some(item) = Override::from_flag(&argument) {
            prop_assert!(argument.starts_with(&item.source.to_string().replace("flag ", "")));
            prop_assert!(argument.ends_with(item.value.expose()));
        }
    }

    #[test]
    fn a_list_keeps_the_order_of_every_operator(
        start in proptest::collection::vec("[a-z]{1,3}", 0..3),
        steps in proptest::collection::vec(
            (0_usize..3, proptest::collection::vec("[a-z]{1,3}", 0..3)), 0..4
        ),
    ) {
        let mut expected = start.clone();
        let mut overrides = vec![flag(&format!("--env_files={}", serde_json::json!(start)))];
        for (sign, items) in steps {
            overrides.push(flag(&format!("--env_files{}{}", ["=", "+=", "^="][sign], serde_json::json!(items))));
            expected = match sign {
                0 => items,
                1 => [expected, items].concat(),
                _ => [items, expected].concat(),
            };
        }
        let mut tree = empty();

        prop_assert_eq!(apply(&mut tree, overrides.iter()), []);

        prop_assert_eq!(crate::config::env_files(&tree), expected);
    }
}
