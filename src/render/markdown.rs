//! The Markdown output: the notes in the `minijinja` template of `markdown.template`.
//!
//! The template reads the document of `--format=json`, made from the same value, and nothing else. There is no template
//! loader, and the features of `minijinja` that load other templates are off, so a template cannot read a file.

use minijinja::syntax::SyntaxConfig;
use minijinja::value::Serde;
use minijinja::{AutoEscape, Environment, UndefinedBehavior};
use thiserror::Error;

use super::json;
use crate::notes::model::ReleaseNotes;

#[cfg(test)]
mod tests;

/// Why a template does not work. The message starts with the line in the template. The caller knows where the template
/// is from, and must name it.
#[derive(Debug, Error)]
#[error("{0}")]
pub struct Error(String);

impl Error {
    /// Describes a problem that `minijinja` found.
    fn new(error: &minijinja::Error) -> Self {
        let line = error.line().map(|line| format!("template line {line}: "));
        let detail = error.detail().map(|detail| format!(": {detail}"));
        Self(format!(
            "{}{}{}",
            line.unwrap_or_default(),
            error.kind(),
            detail.unwrap_or_default()
        ))
    }
}

/// Checks the syntax of `template`, before any work that the notes need.
///
/// A key that the data does not have and an unknown filter come up only in [`render`].
///
/// # Errors
///
/// Fails when the template is not valid `minijinja`.
pub fn check(template: &str) -> Result<(), Error> {
    environment()
        .and_then(|environment| environment.template_from_str(template).map(drop))
        .map_err(|error| Error::new(&error))
}

/// Writes the notes as Markdown with `template`. `schema_url` is the value of the `$schema` key, as in the JSON output.
///
/// # Errors
///
/// Fails when the template is not valid, reads a key that the data does not have, or uses a value in a wrong way.
pub fn render(template: &str, notes: &ReleaseNotes, schema_url: &str) -> Result<String, Error> {
    environment()
        .and_then(|environment| environment.render_str(template, Serde(json::document(notes, schema_url))))
        .map_err(|error| Error::new(&error))
}

/// Makes the environment that every template runs in.
///
/// Block tags keep the whitespace around them, as the `minijinja` docs describe, so a template trims it with `{%-` and
/// `-%}` where it wants to. The final newline stays, because the notes are a text file.
fn environment() -> Result<Environment<'static>, minijinja::Error> {
    let mut environment = Environment::new();
    environment.set_syntax(SyntaxConfig::builder().keep_trailing_newline(true).build()?);
    environment.set_undefined_behavior(UndefinedBehavior::Strict);
    environment.set_auto_escape_callback(|_| AutoEscape::None);
    // Off by default in a release build. An error about an undefined key then does not name the key.
    environment.set_debug(true);
    Ok(environment)
}
