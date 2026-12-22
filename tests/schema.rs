//! Checks that the committed JSON Schemas are the ones the code generates.
//!
//! To write them again after a change of the types or their docs, run `UPDATE_SCHEMAS=1 cargo test --test schema`.

use std::error::Error;
use std::path::Path;
use std::{env, fs};

use shipnotes::render::json;

#[test]
fn the_committed_output_schema_is_current() -> Result<(), Box<dyn Error>> {
    let path = Path::new(env!("CARGO_MANIFEST_DIR")).join("schema/v2/shipnotes-output.schema.json");
    let generated = serde_json::to_string_pretty(&json::schema())? + "\n";
    if env::var_os("UPDATE_SCHEMAS").is_some() {
        fs::write(&path, &generated)?;
    }
    assert!(
        fs::read_to_string(&path)? == generated,
        "{} is out of date. Run `UPDATE_SCHEMAS=1 cargo test --test schema` and review the diff.",
        path.display()
    );
    Ok(())
}
