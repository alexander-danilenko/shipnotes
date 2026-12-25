//! The JSON Schema of the config files, and what the code reads from it: the keys that an override can set.

use std::collections::BTreeMap;

use schemars::generate::SchemaSettings;
use schemars::transform::{RecursiveTransform, Transform as _};
use schemars::{Schema, SchemaGenerator, json_schema};
use serde_json::{Map, Value as Json, json};

use super::model::Config;
use super::tree::{Node, Source, Value, join};
use super::{DEFAULT, Error, Gate, parse};
use crate::routing::{DEFINITIONS, ValueKind};

/// The shape of a rule name and of a tag, as the decoder checks it. The Markdown output writes a tag inside HTML, so it
/// has no special character.
pub(super) const NAME_PATTERN: &str = "^[a-z0-9][a-z0-9_-]*$";

/// The type of a config key, which decides how to read the text of an override.
#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub(super) enum Kind {
    /// The text is the value, so `1234567` stays a string.
    String,
    /// The text is `true` or `false`.
    Bool,
    /// The text is a JSON array.
    List,
}

/// Returns every key that an override can set. A list is one key: an override never reaches inside an item.
pub(super) fn keys() -> BTreeMap<String, Kind> {
    let mut keys = BTreeMap::new();
    collect_keys(generate().as_value(), "", &mut keys);
    keys
}

/// Adds the keys of the map that `schema` describes.
fn collect_keys(schema: &Json, path: &str, keys: &mut BTreeMap<String, Kind>) {
    let properties = schema.get("properties").and_then(Json::as_object);
    for (name, property) in properties.into_iter().flatten() {
        let key = join(path, name);
        let kind = match property.get("type").and_then(Json::as_str) {
            Some("object") => {
                collect_keys(property, &key, keys);
                continue;
            }
            Some("array") => Kind::List,
            Some("boolean") => Kind::Bool,
            _ => Kind::String,
        };
        keys.insert(key, kind);
    }
}

/// Generates the JSON Schema of the config files, with the defaults of the built-in config. The committed copy is in
/// `schema/`.
///
/// # Errors
///
/// Fails when the built-in config is not valid YAML.
pub fn schema() -> Result<Schema, Error> {
    let defaults = parse(DEFAULT, |line| Source::Default { line }, Gate::Main, &mut Vec::new())?;
    let mut schema = generate();
    RecursiveTransform(clean_up).transform(&mut schema);
    describe_layer(&mut schema, &defaults);
    // An editor that completes the key would paste the whole template.
    if let Some(template) = schema.pointer_mut("/properties/markdown/properties/template") {
        template.as_object_mut().and_then(|template| template.remove("default"));
    }
    Ok(schema)
}

/// Generates the plain schema of [`Config`]. Subschemas are inline, because not every YAML editor follows a `$ref`
/// that has a description beside it.
fn generate() -> Schema {
    SchemaSettings::draft2020_12()
        .with(|settings| settings.inline_subschemas = true)
        .into_generator()
        .into_root_schema_for::<Config>()
}

/// Puts each description on one line, and drops the type `null`. The config reads a `null` as "not set", but an editor
/// should not offer it.
fn clean_up(schema: &mut Schema) {
    if let Some(Json::String(description)) = schema.get_mut("description") {
        *description = description.replace('\n', " ");
    }
    if let Some(kind) = schema.get_mut("type")
        && let Some(first) = kind.get(0).cloned()
    {
        *kind = first;
    }
}

/// Makes the schema describe one layer: no key is required, because another layer can set it, and each key shows its
/// default.
fn describe_layer(schema: &mut Schema, defaults: &Node) {
    schema.remove("required");
    let properties = schema.get_mut("properties").and_then(Json::as_object_mut);
    for (name, property) in properties.into_iter().flatten() {
        let Ok(property) = <&mut Schema>::try_from(property) else {
            continue;
        };
        match defaults.get(name).map(|node| (node, to_json(node))) {
            // A section without a default is `null`.
            Some((node, Json::Object(_) | Json::Null)) => {
                describe_layer(property, node);
                // So is one with every key in a comment, as in the templates.
                property.insert("type".to_owned(), json!(["object", "null"]));
            }
            Some((_, default)) => {
                property.insert("default".to_owned(), default);
            }
            None => {}
        }
    }
}

/// Converts a default value.
pub(super) fn to_json(node: &Node) -> Json {
    match &node.value {
        Value::String(text) => json!(text),
        Value::Plain(text) => node.boolean().map_or_else(|| json!(text), Json::Bool),
        Value::Bool(value) => json!(value),
        Value::List(items) => items.iter().map(to_json).collect(),
        Value::Map(entries) => entries
            .iter()
            .map(|(key, entry)| (key.clone(), to_json(entry)))
            .collect(),
        Value::Null | Value::Other => Json::Null,
    }
}

/// Describes `jira.projects`.
pub(super) fn projects(_generator: &mut SchemaGenerator) -> Schema {
    json_schema!({ "type": "array", "items": {
        "type": "object",
        "additionalProperties": { "type": "string" },
        "minProperties": 1,
        "maxProperties": 1,
    } })
}

/// Describes `jira.fields`.
pub(super) fn jira_fields(_generator: &mut SchemaGenerator) -> Schema {
    json_schema!({ "type": "array", "items": {
        "type": "object",
        "propertyNames": { "pattern": "^[a-z][a-z0-9_]*$" },
        "additionalProperties": { "type": "string" },
        "minProperties": 1,
        "maxProperties": 1,
    } })
}

/// Describes `routing`. The file has one map for each [`crate::routing::Rule`], with the conditions as its keys.
pub(super) fn routing(generator: &mut SchemaGenerator) -> Schema {
    // The conditions nest, so they are the one part that needs a definition of its own.
    let conditions = json!({
        "description": "Conditions that must all hold.",
        "type": "object",
        "properties": condition_properties(),
        "minProperties": 1,
        "additionalProperties": false,
    });
    generator.definitions_mut().insert("Conditions".to_owned(), conditions);
    let mut properties = condition_properties();
    properties.insert(
        "name".to_owned(),
        json!({
            "description": "The id of the rule in the JSON output. It is optional and must be unique. The id of a \
                rule without a name is its place, such as routing[0].",
            "type": "string",
            "pattern": NAME_PATTERN,
        }),
    );
    properties.insert(
        "actions".to_owned(),
        json!({
            "description": "What to do with a matching commit, in order.",
            "type": "array",
            "minItems": 1,
            "items": { "oneOf": [
                { "description": "Drops the commit from the notes.", "const": "skip" },
                { "description": "Runs no later rule for the commit.", "const": "break" },
                action("add_group", &json!({
                    "description": "Adds the commit to this group.",
                    "type": "string",
                    "minLength": 1,
                })),
                action("tag", &json!({
                    "description": "Adds this tag to the commit.",
                    "type": "string",
                    "pattern": NAME_PATTERN,
                })),
                action("fail", &json!({
                    "description": "Fails the release gate for the commit, with this reason. The notes are still \
                        written, and shipnotes exits with code 2.",
                    "type": "string",
                    "minLength": 1,
                })),
            ] },
        }),
    );
    json_schema!({ "type": "array", "items": {
        "type": "object",
        "properties": properties,
        "required": ["actions"],
        "additionalProperties": false,
    } })
}

/// Describes an action that is a map with one entry.
fn action(key: &str, value: &Json) -> Json {
    json!({
        "type": "object",
        "properties": { key: value },
        "required": [key],
        "additionalProperties": false,
    })
}

/// Describes every condition key, from the one table that defines them.
fn condition_properties() -> Map<String, Json> {
    let conditions = json!({ "$ref": "#/$defs/Conditions" });
    let list =
        |description: &str| json!({ "description": description, "type": "array", "minItems": 1, "items": conditions });
    let mut properties = Map::from_iter([
        ("and".to_owned(), list("Holds when every map in the list holds.")),
        ("or".to_owned(), list("Holds when at least one map in the list holds.")),
        ("not".to_owned(), conditions),
    ]);
    for definition in DEFINITIONS {
        let needs = if definition.needs_jira {
            " It needs jira.enabled."
        } else {
            ""
        };
        let description = format!("{}{needs}", definition.description);
        let schema = match definition.value {
            ValueKind::Regex(_) => json!({
                "description": description,
                "type": "string",
                "pattern": "^/.+/[ims]*$",
            }),
            ValueKind::Bool(_) => json!({ "description": description, "type": "boolean" }),
        };
        properties.insert(definition.key.to_owned(), schema);
    }
    properties
}
