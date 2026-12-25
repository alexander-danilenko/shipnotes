//! Checks the JSON output against the golden files, and the golden files against the schema.

use std::error::Error;
use std::fs;
use std::path::{Path, PathBuf};

use serde_json::{Value, json};
use shipnotes::notes::model::ReleaseNotes;
use shipnotes::render;

/// The schema URL in the golden files.
const SCHEMA_URL: &str = "https://example.com/shipnotes-output.schema.json";

/// One fixture: the file name without its extension, the model and the exact JSON output.
struct Case {
    name: String,
    notes: Value,
    golden: String,
}

#[test]
fn every_case_renders_to_its_golden_file_byte_for_byte() -> Result<(), Box<dyn Error>> {
    for case in cases()? {
        let notes: ReleaseNotes = serde_json::from_value(case.notes)?;
        let output = render::json::render(&notes, SCHEMA_URL)?;
        assert_eq!(
            render::json::read(&output)?,
            notes,
            "{} changes when it is read",
            case.name
        );
        assert!(
            output == case.golden,
            "{} differs from its golden file:\n{output}",
            case.name
        );
    }
    Ok(())
}

#[test]
fn every_golden_file_is_valid_against_the_generated_schema() -> Result<(), Box<dyn Error>> {
    let schema = render::json::schema().to_value();
    for case in cases()? {
        let problems = problems(&schema, &schema, &serde_json::from_str(&case.golden)?, "");
        assert!(problems.is_empty(), "{}: {}", case.name, problems.join("\n"));
    }
    Ok(())
}

/// Each edit breaks one rule of the contract. The schema and the reader must refuse it.
#[test]
fn the_schema_and_the_reader_refuse_a_broken_document() -> Result<(), Box<dyn Error>> {
    let edits = [
        ("/commits_order", json!([1])),
        ("/generated_at", json!(0)),
        ("/run/range_start/source", json!("elsewhere")),
        ("/tickets/PROJ-1/match_filter", json!("yes")),
        ("/tickets/PROJ-1/fields", json!({ "flagged": 1 })),
        ("/rules/routing[0]/index", json!(-1)),
        ("/rules/routing[0]/actions/0/kind", json!("explode")),
        (
            "/projects/PROJ",
            json!({ "key": "", "title": "", "tickets": [], "extra": 1 }),
        ),
        (
            "/gate_failures",
            json!([{ "check": "x", "reason": "", "commit": "", "ticket": "" }]),
        ),
    ];
    for (pointer, value) in edits {
        let document = refused_by_the_schema(pointer, &value)?;
        assert!(
            render::json::read(&document).is_err(),
            "the reader accepts {value} at {pointer}"
        );
    }
    Ok(())
}

/// The output always has every key, but a user can edit the input of `shipnotes render`.
#[test]
fn the_reader_accepts_an_empty_value_that_the_schema_refuses() -> Result<(), Box<dyn Error>> {
    let edits = [
        ("/run", json!(null)),
        ("/commits_order", json!(null)),
        ("/run/shipped_ref/source", json!("")),
        ("/groups/Features", json!({ "commits": [], "tickets": {} })),
    ];
    for (pointer, value) in edits {
        render::json::read(&refused_by_the_schema(pointer, &value)?)?;
    }
    Ok(())
}

/// The links are not in every saved document, and a missing key is read as empty.
#[test]
fn the_reader_accepts_a_document_without_the_links_to_jira() -> Result<(), Box<dyn Error>> {
    for case in cases()? {
        let mut document: Value = serde_json::from_str(&case.golden)?;
        let mut remove = |pointer, key| document.pointer_mut(pointer)?.as_object_mut()?.remove(key);
        assert!(remove("", "jira_url").is_some() && remove("/run", "jira_filter_url").is_some());

        let mut expected: ReleaseNotes = serde_json::from_value(case.notes)?;
        expected.jira_url.clear();
        expected.run.jira_filter_url.clear();
        assert_eq!(
            render::json::read(&document.to_string())?,
            expected,
            "{} is read wrong",
            case.name
        );
    }
    Ok(())
}

/// Puts `value` at `pointer` in a golden file, and checks that the schema refuses the result.
fn refused_by_the_schema(pointer: &str, value: &Value) -> Result<String, Box<dyn Error>> {
    let schema = render::json::schema().to_value();
    let case = cases()?.into_iter().find(|case| case.name == "ticket_fields");
    let mut document: Value = serde_json::from_str(&case.ok_or("the ticket_fields case is missing")?.golden)?;
    *document.pointer_mut(pointer).ok_or(pointer)? = value.clone();
    assert!(
        !problems(&schema, &schema, &document, "").is_empty(),
        "the schema accepts {value} at {pointer}"
    );
    Ok(document.to_string())
}

/// Reads every fixture of `testdata/cases` with its golden file.
fn cases() -> Result<Vec<Case>, Box<dyn Error>> {
    let testdata = Path::new(env!("CARGO_MANIFEST_DIR")).join("testdata");
    let paths = fs::read_dir(testdata.join("cases"))?
        .map(|entry| entry.map(|entry| entry.path()))
        .collect::<Result<Vec<PathBuf>, _>>()?;
    assert!(!paths.is_empty(), "there are no cases");
    paths
        .iter()
        .map(|path| {
            let name = path
                .file_stem()
                .and_then(|stem| stem.to_str())
                .ok_or("a case has no name")?
                .to_owned();
            let mut case: Value = serde_json::from_str(&fs::read_to_string(path)?)?;
            Ok(Case {
                notes: case.get_mut("notes").ok_or("a case has no notes")?.take(),
                golden: fs::read_to_string(testdata.join("golden").join(format!("{name}.json.golden")))?,
                name,
            })
        })
        .collect()
}

/// Lists where `value` breaks `schema`, whose `$ref`s point into `root`.
///
/// shortcut: it knows only the keywords that the generated schema uses, and reports any other one as a problem, so a
/// rule can never be skipped in silence. Use the `jsonschema` crate when the schemas need many more keywords.
fn problems(root: &Value, schema: &Value, value: &Value, at: &str) -> Vec<String> {
    let mut found = Vec::new();
    let Some(rules) = schema.as_object() else {
        return vec![format!("{at}: the schema {schema} is not an object")];
    };
    for (keyword, rule) in rules {
        let holds = match keyword.as_str() {
            "$schema" | "$defs" | "title" | "description" | "examples" => true,
            "$ref" => {
                let target = rule
                    .as_str()
                    .and_then(|reference| root.pointer(reference.trim_start_matches('#')));
                found.extend(target.map_or_else(
                    || vec![format!("{at}: {rule} is not in the schema")],
                    |target| problems(root, target, value, at),
                ));
                true
            }
            "type" => match rule.as_str() {
                Some("object") => value.is_object(),
                Some("array") => value.is_array(),
                Some("string") => value.is_string(),
                Some("boolean") => value.is_boolean(),
                Some("integer") => value.is_i64() || value.is_u64(),
                _ => false,
            },
            "const" => value == rule,
            "enum" => rule.as_array().is_some_and(|allowed| allowed.contains(value)),
            "oneOf" => rule.as_array().is_some_and(|options| {
                let valid = options
                    .iter()
                    .filter(|option| problems(root, option, value, at).is_empty());
                valid.count() == 1
            }),
            "minimum" => value.as_f64() >= rule.as_f64(),
            "required" => rule.as_array().is_some_and(|keys| {
                keys.iter()
                    .all(|key| key.as_str().is_some_and(|key| value.get(key).is_some()))
            }),
            "items" => {
                for (index, item) in value.as_array().into_iter().flatten().enumerate() {
                    found.extend(problems(root, rule, item, &format!("{at}/{index}")));
                }
                true
            }
            "properties" => {
                for (key, property) in rule.as_object().into_iter().flatten() {
                    if let Some(item) = value.get(key) {
                        found.extend(problems(root, property, item, &format!("{at}/{key}")));
                    }
                }
                true
            }
            "additionalProperties" => {
                let named = rules.get("properties");
                for (key, item) in value.as_object().into_iter().flatten() {
                    if named.is_some_and(|named| named.get(key).is_some()) {
                        continue;
                    }
                    if rule == &json!(false) {
                        found.push(format!("{at}/{key}: the schema has no such key"));
                    } else {
                        found.extend(problems(root, rule, item, &format!("{at}/{key}")));
                    }
                }
                true
            }
            _ => false,
        };
        if !holds {
            found.push(format!("{at}: {value} breaks {keyword}: {rule}"));
        }
    }
    found
}
