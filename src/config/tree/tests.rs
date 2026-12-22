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
        proptest::collection::btree_map("[a-c]", inner, 0..4).prop_map(move |entries| node(Value::Table(entries)))
    });
    proptest::collection::btree_map("[a-c]", entries, 0..4).prop_map(move |entries| node(Value::Table(entries)))
}

/// Lists each value that is not a table, with its key.
fn leaves(node: &Node, key: &str) -> Vec<(String, Node)> {
    match &node.value {
        Value::Table(entries) => entries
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
            // A value above it, or a table in its place, hides it. An empty table hides a value too.
            let is_hidden = upper.at(&key).is_some() || leaves(&upper, "").iter()
                .any(|(other, _)| key.starts_with(&format!("{other}.")));
            prop_assert!(is_hidden || merged.at(&key) == Some(&node));
        }
    }

    #[test]
    fn a_merge_with_itself_or_with_an_empty_table_changes_nothing(tree in tree("only")) {
        let empty = Node { value: Value::Table(BTreeMap::new()), source: Source::Variable("empty".to_owned()) };
        let mut merged = tree.clone();
        merged.merge(empty);
        merged.merge(tree.clone());
        prop_assert_eq!(merged, tree);
    }
}

#[test]
fn a_value_keeps_its_line_through_a_merge() {
    let parse =
        |text, side: &'static str| Node::parse(text, |line| Source::Variable(format!("{side}:{line}"))).unwrap();
    let mut tree = parse(
        "[github]\nrepo = 'a/b'\n[git]\nremote = 'origin'\nlast_ref = 'v1'",
        "main",
    );

    tree.merge(parse(
        "\n\ngit.remote = 'upstream'\n[[routing]]\nor = [\n  {\n  },\n  { x = 1 },\n]",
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
    assert_eq!(rules[0].source.to_string(), "variable local:4");
    let Value::List(tables) = &rules[0].at("or").unwrap().value else {
        panic!("or is a list");
    };
    assert_eq!(tables[1].source.to_string(), "variable local:8");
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
    let tree = Node::parse("[git]\nremote = 'a'", |line| Source::Default { line }).unwrap();

    for key in ["jira", "git.last_ref", "git.remote.x", ""] {
        assert!(tree.at(key).is_none(), "{key}");
    }
}
