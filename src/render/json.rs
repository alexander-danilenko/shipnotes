//! The `--format=json` output, its JSON Schema, and the reader that `shipnotes render` uses.

use schemars::generate::SchemaSettings;
use schemars::transform::RecursiveTransform;
use schemars::{JsonSchema, Schema};
use serde::Serialize;
use serde_json::Value;

use crate::notes::model::ReleaseNotes;

mod reader;

pub use reader::{ReadError, read};

/// The release notes that shipnotes writes with `--format=json`. A Markdown template (`markdown.template`) reads
/// exactly this data, and `shipnotes render` takes it as input and rejects a key that this schema does not list. Each
/// kind of item is a map keyed by hash, name or key, with an `*_order` list beside it, and items refer to each other
/// by key. Every list and map is present, so an empty one is `[]` or `{}`, never `null`.
#[derive(Serialize, JsonSchema)]
#[schemars(title = "shipnotes JSON output", deny_unknown_fields)]
struct Document<'a> {
    /// The URL of this schema, pinned to the shipnotes version that wrote the file. It is optional for
    /// `shipnotes render`. When it names a version, that must be 1.x or 2.x.
    #[serde(rename = "$schema")]
    schema: &'a str,
    /// The keys of the model, beside `$schema` in the same object.
    #[serde(flatten)]
    notes: &'a ReleaseNotes,
}

/// Returns what `--format=json` writes, ready to serialize. The Markdown template reads the same value.
pub(super) fn document<'a>(notes: &'a ReleaseNotes, schema_url: &'a str) -> impl Serialize + 'a {
    Document {
        schema: schema_url,
        notes,
    }
}

/// Writes the notes as JSON with a final newline, after a `$schema` key that holds `schema_url`.
///
/// The bytes are those of the Go version, which used `encoding/json` without HTML escaping: two-space indent, keys in
/// field order, map keys sorted by byte.
///
/// # Errors
///
/// Fails only when `serde_json` cannot write the model.
pub fn render(notes: &ReleaseNotes, schema_url: &str) -> serde_json::Result<String> {
    // Go always escapes these two, because JavaScript once took them for line ends. They can only be inside a string.
    let json = serde_json::to_string_pretty(&document(notes, schema_url))?
        .replace('\u{2028}', r"\u2028")
        .replace('\u{2029}', r"\u2029");
    Ok(json + "\n")
}

/// Generates the JSON Schema of what [`render`] writes. The committed copy is in `schema/v2/`.
#[must_use]
pub fn schema() -> Schema {
    SchemaSettings::draft2020_12()
        .for_serialize()
        .with_transform(RecursiveTransform(clean_up))
        .into_generator()
        .into_root_schema_for::<Document<'_>>()
}

/// Puts each description on one line, so that the schema does not show where the source wraps. Also drops the `format`
/// of integers: `schemars` writes Rust names there, such as `uint64`, and a strict validator refuses unknown formats.
/// The defaults go too: they are for [`read`], and the output always has every key.
fn clean_up(schema: &mut Schema) {
    schema.remove("default");
    if let Some(Value::String(description)) = schema.get_mut("description") {
        *description = description.replace('\n', " ");
    }
    if schema.get("type").is_some_and(|kind| kind == "integer") {
        schema.remove("format");
    }
}
