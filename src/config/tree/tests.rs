//! Merging, and the lines of values.

use proptest::prelude::*;
use serde::de::value::BytesDeserializer;

use super::*;

/// A tree with a source that tells the two sides of a merge apart.
fn tree(side: &'static str) -> impl Strategy<Value = Node> {
    let node = move |value| Node {
        value,
        source: Source::Variable(side.to_owned()),
    };
    let leaf = prop_oneof![
        any::<bool>().prop_map(Value::Bool),
        "[a-z]{0,3}".prop_map(Value::String),
        proptest::collection::vec("[a-z]", 0..3)
            .prop_map(move |items| Value::List(items.into_iter().map(|item| node(Value::String(item))).collect())),
    ];
    let entries = leaf.prop_map(node).prop_recursive(3, 20, 4, move |inner| {
        proptest::collection::btree_map("[a-c]", inner, 0..4).prop_map(move |entries| node(Value::Map(entries)))
    });
    proptest::collection::btree_map("[a-c]", entries, 0..4).prop_map(move |entries| node(Value::Map(entries)))
}

/// Lists each value that is not a map, with its key.
fn leaves(node: &Node, key: &str) -> Vec<(String, Node)> {
    match &node.value {
        Value::Map(entries) => entries
            .iter()
            .flat_map(|(name, entry)| leaves(entry, &join(key, name)))
            .collect(),
        _ => vec![(key.to_owned(), node.clone())],
    }
}

proptest! {
    #[test]
    fn a_merge_takes_the_upper_value_and_keeps_every_other_lower_one(lower in tree("lower"), upper in tree("upper")) {
        let mut merged = lower.clone();
        merged.merge(upper.clone());

        for (key, node) in leaves(&upper, "") {
            prop_assert_eq!(merged.at(&key), Some(&node));
        }
        for (key, node) in leaves(&merged, "") {
            prop_assert!(upper.at(&key) == Some(&node) || lower.at(&key) == Some(&node));
        }
        for (key, node) in leaves(&lower, "") {
            // A value above it, or a map in its place, hides it. An empty map hides a value too.
            let is_hidden = upper.at(&key).is_some() || leaves(&upper, "").iter()
                .any(|(other, _)| key.starts_with(&format!("{other}.")));
            prop_assert!(is_hidden || merged.at(&key) == Some(&node));
        }
    }

    #[test]
    fn a_merge_with_itself_or_with_an_empty_map_changes_nothing(tree in tree("only")) {
        let empty = Node { value: Value::Map(BTreeMap::new()), source: Source::Variable("empty".to_owned()) };
        let mut merged = tree.clone();
        merged.merge(empty);
        merged.merge(tree.clone());
        prop_assert_eq!(merged, tree);
    }
}

#[test]
fn a_value_keeps_its_line_through_a_merge() {
    let parse = |text, side: &'static str| {
        Node::parse(text, |line| Source::Variable(format!("{side}:{line}")), &mut Vec::new()).unwrap()
    };
    let mut tree = parse("github:\n  repo: a/b\ngit:\n  remote: origin\n  last_ref: v1", "main");

    tree.merge(parse(
        "\n\ngit: {remote: upstream}\nrouting:\n  - or:\n    - {}\n    -\n      x: 1\n  - # nothing",
        "local",
    ));

    let source = |key: &str| tree.at(key).unwrap().source.to_string();
    assert_eq!(source("github.repo"), "variable main:2");
    assert_eq!(source("git"), "variable main:3");
    assert_eq!(source("git.last_ref"), "variable main:5");
    assert_eq!(source("git.remote"), "variable local:3");
    let Value::List(rules) = &tree.at("routing").unwrap().value else {
        panic!("routing is a list");
    };
    assert_eq!(rules[0].source.to_string(), "variable local:5");
    assert_eq!(rules[1].source.to_string(), "variable local:9");
    let Value::List(maps) = &rules[0].at("or").unwrap().value else {
        panic!("or is a list");
    };
    assert_eq!(maps[1].source.to_string(), "variable local:8");
}

#[test]
fn a_json_text_must_be_one_json_value() {
    let source = Source::Variable("A".to_owned());

    assert!(Node::from_json("[1, -1, 1.5, null]", &source).is_ok());
    assert!(Node::from_json("[] []", &source).unwrap_err().is_syntax());

    let bytes: BytesDeserializer<'_, serde_json::Error> = BytesDeserializer::new(b"x");
    let error = Json(&source).deserialize(bytes).unwrap_err();
    assert_eq!(error.to_string(), "invalid type: byte array, expected a JSON value");
}

#[test]
fn a_key_that_is_not_there_has_no_value() {
    let tree = Node::parse("git: {remote: a}", |line| Source::Default { line }, &mut Vec::new()).unwrap();

    for key in ["jira", "git.last_ref", "git.remote.x", ""] {
        assert!(tree.at(key).is_none(), "{key}");
    }
}

/// Parses YAML. The error is its line, key and message, and a repeated key is an error too.
fn yaml(text: &str) -> Result<Node, String> {
    let mut problems = Vec::new();
    let node = Node::parse(text, |line| Source::Variable(line.to_string()), &mut problems);
    let node = node.map_err(|problem| problem.to_string())?;
    problems.first().map_or(Ok(node), |problem| Err(problem.to_string()))
}

/// Returns the value of `key` in YAML without problems.
fn value(text: &str, key: &str) -> Value {
    yaml(text)
        .unwrap_or_else(|error| panic!("{text}: {error}"))
        .at(key)
        .unwrap()
        .value
        .clone()
}

fn string(text: &str) -> Value {
    Value::String(text.to_owned())
}

fn plain(text: &str) -> Value {
    Value::Plain(text.to_owned())
}

#[test]
fn a_scalar_without_quotes_keeps_its_text_and_one_with_quotes_is_a_string() {
    for text in [
        "Fixes",
        "12",
        "1.20",
        "0x1F",
        "1_000",
        "2024-01-02",
        "yes",
        "true",
        ".inf",
        "=",
        "/^a\\b/i",
    ] {
        assert_eq!(value(&format!("a: {text}"), "a"), plain(text));
        assert_eq!(value(&format!("a: '{text}'"), "a"), string(text));
    }
    for text in ["", "~", "null", "Null", "NULL"] {
        assert_eq!(value(&format!("a: {text}"), "a"), Value::Null);
        assert_eq!(value(&format!("a: '{text}'"), "a"), string(text));
    }
    assert_eq!(value(r#"a: "x\n\\d""#, "a"), string("x\n\\d"));
    assert_eq!(value("a: |\n  x: 'y'\n    \\d\n\nb: 1", "a"), string("x: 'y'\n  \\d\n"));
    assert_eq!(value("a: >-\n  x\n  y\n", "a"), string("x y"));
    assert_eq!(value("a: x\n  y", "a"), plain("x y"));
}

#[test]
fn a_bool_is_a_word_of_yaml_1_1_without_quotes() {
    let boolean = |text: &str| yaml(&format!("a: {text}")).unwrap().at("a").unwrap().boolean();

    for text in ["true", "True", "TRUE", "yes", "on", "y", "!!bool 'yes'"] {
        assert_eq!(boolean(text), Some(true), "{text}");
    }
    for text in ["false", "no", "Off", "N"] {
        assert_eq!(boolean(text), Some(false), "{text}");
    }
    for text in ["'true'", "\"yes\"", "!!str true", "1", "maybe", "~", "[true]"] {
        assert_eq!(boolean(text), None, "{text}");
    }
}

#[test]
fn a_tag_changes_only_whether_a_scalar_is_a_string() {
    for (text, expected) in [
        ("!!str 12", string("12")),
        ("!!str ~", string("~")),
        ("!!str", string("")),
        ("!!int '12'", plain("12")),
        ("!!null ''", Value::Null),
        ("!own x", plain("x")),
        ("!own 'x'", string("x")),
        ("!!seq []", Value::List(Vec::new())),
        ("!own {}", Value::Map(BTreeMap::new())),
        // Its text is not the value.
        ("!!binary aGVsbG8=", Value::Other),
    ] {
        assert_eq!(value(&format!("a: {text}"), "a"), expected, "{text}");
    }
}

#[test]
fn every_scalar_key_is_a_text_but_no_other_key_is_valid() {
    assert_eq!(
        value("jira: {projects: {no: a, 12: a, ~: a, 'x y': a}}", "jira.projects.no"),
        plain("a")
    );
    assert_eq!(value("12: a", "12"), plain("a"));
    assert_eq!(value("~: a", "~"), plain("a"));

    for key in ["? [s3cret]\n", "{s3cret: 1}", "*x "] {
        assert_eq!(
            yaml(&format!("a: &x s3cret\nb:\n  {key}: y")).unwrap_err(),
            "variable 3: b: a key must be a text, not a list, a map or an alias"
        );
    }
}

#[test]
fn a_merge_key_is_an_ordinary_key() {
    // Version 1 did not follow it either, and the decoder reports it as an unknown key.
    assert_eq!(value("a: &x {b: 1}\nc:\n  <<: *x", "c.<<.b"), plain("1"));
}

#[test]
fn an_alias_copies_the_last_value_with_its_anchor() {
    let text = "a: &x [1]\nb: *x\nc: &x {d: &y 2}\ne:\n  - *x\n  - *y\n&key f: *key\n";
    let tree = yaml(text).unwrap();

    assert_eq!(tree.at("b").unwrap().value, tree.at("a").unwrap().value);
    assert_eq!(tree.at("b").unwrap().source.to_string(), "variable 2");
    let Value::List(items) = &tree.at("e").unwrap().value else {
        panic!("e is a list");
    };
    assert_eq!(items[0].source.to_string(), "variable 5");
    assert_eq!(items[0].at("d").unwrap().value, plain("2"));
    assert_eq!(items[0].at("d").unwrap().source.to_string(), "variable 3");
    assert_eq!(items[1].value, plain("2"));
    assert_eq!(tree.at("f").unwrap().value, string("f"));
}

#[test]
fn an_alias_to_nothing_or_to_itself_is_an_error() {
    for text in ["a: *s3cret", "a: *s3cret\nb: &s3cret 1"] {
        let error = yaml(text).unwrap_err();
        assert!(error.starts_with("variable 1: not valid YAML: "), "{error}");
        assert!(!error.contains("s3cret"), "{error}");
    }
    assert_eq!(
        yaml("a: &x\n  - *x").unwrap_err(),
        "variable 2: a[0]: the alias is inside the value that it names"
    );
}

#[test]
fn aliases_cannot_fill_the_memory_or_the_stack() {
    let too_much = "the aliases of this file copy too much. Write the value here without an alias";
    let chain = |levels, first: &str, next: &dyn Fn(usize) -> String| {
        let lines = (1..=levels).map(|index| format!("a{index}: &a{index} {}\n", next(index - 1)));
        format!("a0: &a0 {first}\n{}", lines.collect::<String>())
    };

    // Ten copies of ten copies, and so on. Five levels are over the limit, and still fit in the memory without it.
    let laughs = chain(5, "ha", &|last| {
        format!("[{}]", vec![format!("*a{last}"); 10].join(","))
    });
    assert_eq!(yaml(&laughs).unwrap_err(), format!("variable 6: a5[2]: {too_much}"));
    // One long text.
    let long = format!("a: &a {}\nb: [*a, *a, *a]", "x".repeat(40_000));
    assert_eq!(yaml(&long).unwrap_err(), format!("variable 2: b[2]: {too_much}"));
    let long = format!("a: &a {{{}: 1}}\nb: [*a, *a, *a]", "x".repeat(900));
    assert!(yaml(&long).is_ok());
    let long = format!("a: &a {{k: {}}}\nb: [*a, *a, *a]", "x".repeat(40_000));
    assert_eq!(yaml(&long).unwrap_err(), format!("variable 2: b[2]: {too_much}"));
    // An empty map counts too: each copy has the size 401.
    let empty = format!(
        "a: &a [{}]\nb: [{}]",
        vec!["{}"; 400].join(","),
        vec!["*a"; 300].join(",")
    );
    assert_eq!(yaml(&empty).unwrap_err(), format!("variable 2: b[249]: {too_much}"));
    // Each value is one level deeper than the one before.
    let deep = chain(500, "[]", &|last| format!("[*a{last}]"));
    assert_eq!(yaml(&deep).unwrap_err(), format!("variable 128: a127[0]: {too_much}"));
}

#[test]
fn a_file_cannot_nest_without_limit() {
    let nested = |levels| yaml(&format!("{}x", "- ".repeat(levels)));

    assert!(nested(MAX_DEPTH - 1).is_ok());
    for levels in [MAX_DEPTH, 100_000] {
        let error = nested(levels).unwrap_err();
        assert_eq!(error, "variable 1: too many lists and maps inside each other");
    }
    assert!(yaml(&"[".repeat(100_000)).is_err());
}

#[test]
fn a_file_is_one_document() {
    for text in ["", "# a\n\n# b\n", "---\n", "---\n# a\n", "~"] {
        assert_eq!(yaml(text).unwrap().value, Value::Null, "{text}");
    }
    for text in [
        "---\na: 1\n",
        "---\na: 1\n...\n",
        "%YAML 1.1\n---\na: 1",
        "a: 1\n...\n# b\n",
    ] {
        assert_eq!(value(text, "a"), plain("1"), "{text}");
    }
    for text in ["a: 1\n---\nb: 2\n", "a: 1\n---\n", "a: 1\n...\nb: 2\n"] {
        let error = yaml(text).unwrap_err();
        assert!(error.contains(": a second YAML document starts here"), "{error}");
    }
}

#[test]
fn a_file_can_have_windows_line_ends_a_byte_order_mark_and_tabs_between_words() {
    let tree = yaml("\u{feff}a:\r\n  b: |\r\n    x\r\n    y\r\nc:\t1\t# d\r\n").unwrap();

    assert_eq!(tree.at("a.b").unwrap().value, string("x\ny\n"));
    assert_eq!(tree.at("c").unwrap().value, plain("1"));
    assert_eq!(tree.at("c").unwrap().source.to_string(), "variable 5");
    assert!(
        yaml("a:\n\tb: 1")
            .unwrap_err()
            .starts_with("variable 2: not valid YAML: tabs")
    );
}

#[test]
fn a_syntax_error_names_the_line_and_the_cure_but_not_the_text() {
    for text in [
        "\nsubject: /^s3cret: x/",
        "\nsubject: \"/s3cret\\d/\"",
        "\n[{subject: /s3cret: x/}]",
        "\n[{subject: /[a-z]s3cret/}]",
        "\nactions: subject: /s3cret/",
        "\ntoken: 's3cret",
        "\ntoken: @s3cret",
        "\ntoken: %s3cret",
        "\ntoken: `s3cret`",
        "\ntoken: !s3cret!x!y z",
        "\ntoken: \"\\us3cret\"",
        "\ntoken: |s3cret\n x",
        "\ntoken: 's3cret' s3cret",
        "\ntoken: [s3cret}",
        "\n&s3cret &s3cret token: x",
    ] {
        let error = yaml(text).unwrap_err();
        assert!(error.starts_with("variable 2: not valid YAML: "), "{text}: {error}");
        assert!(error.ends_with("in single quotes"), "{error}");
        assert!(!error.contains("s3cret"), "{text}: {error}");
    }
}

proptest! {
    #[test]
    fn no_text_stops_the_program(text in "[a-c \\n\\t\\r'\"\\[\\]{}:,#&*!|>?%@`~.<-]{0,60}") {
        // An error is fine, a panic is not.
        prop_assert!(yaml(&text).map_or_else(|error| error.starts_with("variable "), |_| true));
    }
}
