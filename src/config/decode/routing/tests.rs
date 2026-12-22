//! The schema of the routing rules is written by hand, so these tests tie it to the decoder.

use std::collections::BTreeSet;

use proptest::prelude::*;
use regex::Regex;
use serde_json::{Value as Json, json};

use super::is_name;
use crate::config::schema::{NAME_PATTERN, schema};
use crate::config::tests::{JIRA, load};
use crate::routing::DEFINITIONS;

/// Returns the part of the generated schema at `pointer`.
fn part(pointer: &str) -> Json {
    schema().unwrap().pointer(pointer).unwrap().clone()
}

/// Makes the smallest value that `schema` allows.
fn sample(schema: &Json) -> Json {
    if let Some(word) = schema.get("const") {
        return word.clone();
    }
    if schema.get("$ref").is_some() {
        return json!({ "subject": "/x/" });
    }
    match schema["type"].as_str().unwrap() {
        "boolean" => json!(true),
        "string" => {
            let pattern = Regex::new(schema.get("pattern").map_or("", |it| it.as_str().unwrap())).unwrap();
            json!(["x", "/x/"].iter().find(|text| pattern.is_match(text)).unwrap())
        }
        "array" => json!([sample(&schema["items"])]),
        "object" => {
            let required = schema["required"]
                .as_array()
                .unwrap()
                .iter()
                .map(|it| it.as_str().unwrap());
            required.map(|key| (key, sample(&schema["properties"][key]))).collect()
        }
        other => panic!("no sample for {other}"),
    }
}

/// Checks that the decoder takes `rule`.
fn assert_accepted(rule: &Json) {
    let result = load(&[(".shipnotes.toml", JIRA)], &[], &[&format!("--routing=[{rule}]")]);

    assert!(result.is_ok(), "{rule}: {}", result.unwrap_err());
}

/// Returns the keys of the conditions together with `others`.
fn condition_keys_and<'k>(others: &[&'k str]) -> BTreeSet<&'k str> {
    let combinators = ["and", "or", "not"];
    let conditions = DEFINITIONS.iter().map(|definition| definition.key);
    conditions.chain(combinators).chain(others.iter().copied()).collect()
}

#[test]
fn the_decoder_takes_every_key_of_a_rule_in_the_schema() {
    let properties = part("/properties/routing/items/properties");
    let mut properties = properties.as_object().unwrap().clone();
    let keys: BTreeSet<_> = properties.keys().map(String::as_str).collect();
    assert_eq!(keys, condition_keys_and(&["name", "actions"]));

    properties.remove("actions");
    for (key, schema) in properties {
        assert_accepted(&json!({ "actions": ["skip"], key: sample(&schema) }));
    }
}

#[test]
fn the_decoder_takes_every_nested_condition_in_the_schema() {
    let properties = part("/$defs/Conditions/properties");
    let properties = properties.as_object().unwrap();
    let keys: BTreeSet<_> = properties.keys().map(String::as_str).collect();
    assert_eq!(keys, condition_keys_and(&[]));

    for (key, schema) in properties {
        assert_accepted(&json!({ "actions": ["skip"], "not": { key: sample(schema) } }));
    }
}

#[test]
fn the_decoder_takes_every_action_in_the_schema() {
    let actions = part("/properties/routing/items/properties/actions/items/oneOf");
    let actions: Vec<_> = actions.as_array().unwrap().iter().map(sample).collect();
    assert_eq!(
        actions,
        [
            json!("skip"),
            json!("break"),
            json!({ "add_group": "x" }),
            json!({ "tag": "x" }),
            json!({ "fail": "x" }),
        ]
    );

    for action in actions {
        assert_accepted(&json!({ "actions": [action] }));
    }
}

proptest! {
    #[test]
    fn the_schema_and_the_decoder_agree_on_names(text in "[a-cA-C0-9_ \\né-]{0,4}") {
        prop_assert_eq!(is_name(&text), Regex::new(NAME_PATTERN).unwrap().is_match(&text));
    }
}
