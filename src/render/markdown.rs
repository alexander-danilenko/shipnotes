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

/// What a user with a template of shipnotes 1 needs to know.
const GO_HINT: &str = ". This looks like a Go template, which shipnotes 1 used. shipnotes 2 uses minijinja, so write \
    the template again in its syntax (https://docs.rs/minijinja), or remove it to use the built-in template";

/// Why a template does not work. The message starts with the line in the template. The caller knows where the template
/// is from, and must name it.
#[derive(Debug, Error)]
#[error("{0}")]
pub struct Error(String);

impl Error {
    /// Describes a problem that `minijinja` found in `template`.
    fn new(error: &minijinja::Error, template: &str) -> Self {
        let line = error.line().map(|line| format!("template line {line}: "));
        let detail = error.detail().map(|detail| format!(": {detail}"));
        let hint = go_action_line(template).map(|_| GO_HINT);
        Self(format!(
            "{}{}{}{}",
            line.unwrap_or_default(),
            error.kind(),
            detail.unwrap_or_default(),
            hint.unwrap_or_default()
        ))
    }
}

/// Checks the syntax of `template`, before any work that the notes need.
///
/// A key that the data does not have and an unknown filter come up only in [`render`].
///
/// # Errors
///
/// Fails when the template is not valid `minijinja`, or is a Go template.
pub fn check(template: &str) -> Result<(), Error> {
    let names = environment()
        .and_then(|environment| Ok(environment.template_from_str(template)?.undeclared_variables(false)))
        .map_err(|error| Error::new(&error, template))?;
    // `{{ if .ungrouped }}` is also valid minijinja: the key `ungrouped` of a variable `if`. The `{{ end }}` that Go
    // needs then reads a variable `end`, which the data does not have.
    match go_action_line(template) {
        Some(line) if names.contains("end") => Err(Error(format!("template line {line}: syntax error{GO_HINT}"))),
        _ => Ok(()),
    }
}

/// Writes the notes as Markdown with `template`. `schema_url` is the value of the `$schema` key, as in the JSON output.
///
/// # Errors
///
/// Fails when the template is not valid, reads a key that the data does not have, or uses a value in a wrong way.
pub fn render(template: &str, notes: &ReleaseNotes, schema_url: &str) -> Result<String, Error> {
    environment()
        .and_then(|environment| environment.render_str(template, Serde(json::document(notes, schema_url))))
        .map_err(|error| Error::new(&error, template))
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

/// Returns the line of the first `{{ }}` that looks like Go. Text in `{# #}`, `{% %}` and `{% raw %}` is not code of a
/// `{{ }}`, so it does not count: a user can keep the old template in a comment.
///
/// This is a guess, because `minijinja` allows a space before a dot. So use it only to explain a template that fails.
fn go_action_line(template: &str) -> Option<usize> {
    let mut rest = template;
    while let Some((_, tag)) = rest.split_once('{') {
        let end = match tag.chars().next() {
            Some('{') => "}}",
            Some('#') => "#}",
            Some('%')
                if tag
                    .trim_start_matches(|it: char| !it.is_alphabetic())
                    .starts_with("raw") =>
            {
                "endraw"
            }
            Some('%') => "%}",
            _ => {
                rest = tag;
                continue;
            }
        };
        let (content, after) = tag.split_once(end).unwrap_or((tag, ""));
        if end == "}}" && looks_like_go(content) {
            return Some(template.matches('\n').count() - tag.matches('\n').count() + 1);
        }
        rest = after;
    }
    None
}

/// Reports whether the content of a `{{ }}` is a Go comment, or has a word such as `.commits` or `$commit`.
fn looks_like_go(content: &str) -> bool {
    let action = content.trim_start_matches(['{', '-']).trim_start();
    action.starts_with("/*")
        || action
            .split(['"', '\'', '`'])
            .step_by(2) // The other parts are inside quotes.
            .flat_map(|code| code.split(|character: char| character.is_whitespace() || character == '('))
            .any(|word| word.starts_with(['.', '$']))
}
