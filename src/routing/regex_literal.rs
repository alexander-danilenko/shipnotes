//! Reads the `/pattern/flags` notation that every regex in the config uses.

use regex::{Regex, RegexBuilder};
use thiserror::Error;

#[cfg(test)]
mod tests;

/// Why a regex literal cannot be used. The message continues a sentence that starts with the config key, and never
/// shows the literal, because a secret can be there by mistake.
#[derive(Debug, Error)]
pub enum RegexLiteralError {
    /// The text is not between slashes.
    #[error("must be written as /pattern/flags, for example /^fix/i")]
    NotDelimited,
    /// The pattern is empty, which is never what a condition means.
    #[error("has an empty pattern, which matches everything")]
    Empty,
    /// The first flag that is not one of `i`, `m` and `s`.
    #[error("has unknown flag {0:?}; allowed flags are i, m and s")]
    UnknownFlag(char),
    /// The pattern uses `(?=`, `(?!`, `(?<=` or `(?<!`, which the regex engine does not have.
    #[error(
        "uses lookahead or lookbehind, which is not supported; \
        in a routing rule, put the pattern to exclude under `not`"
    )]
    Lookaround,
    /// The regex engine rejects the pattern, for this reason.
    #[error("is not a valid regex: {0}")]
    Invalid(String),
}

/// Compiles a regex written as `/pattern/flags`, such as `/^fix/i`.
///
/// The pattern ends at the last slash, so a slash in it needs no escape. The flags are `i` (ignore case), `m` (`^` and
/// `$` match at each line) and `s` (`.` also matches a line break).
///
/// # Errors
///
/// Returns an error when the text has no slashes around the pattern, the pattern is empty or invalid, or a flag is
/// unknown.
pub fn parse_regex(literal: &str) -> Result<Regex, RegexLiteralError> {
    let Some((pattern, flags)) = literal.strip_prefix('/').and_then(|rest| rest.rsplit_once('/')) else {
        return Err(RegexLiteralError::NotDelimited);
    };
    if pattern.is_empty() {
        return Err(RegexLiteralError::Empty);
    }
    if let Some(flag) = flags.chars().find(|flag| !"ims".contains(*flag)) {
        return Err(RegexLiteralError::UnknownFlag(flag));
    }
    RegexBuilder::new(pattern)
        .case_insensitive(flags.contains('i'))
        .multi_line(flags.contains('m'))
        .dot_matches_new_line(flags.contains('s'))
        .build()
        .map_err(|error| {
            // The engine draws the pattern above its reason.
            let error = error.to_string();
            let reason = error.rsplit_once("\nerror: ").map_or(&*error, |(_, reason)| reason);
            // Its reason for lookaround does not say what to do instead.
            if reason.starts_with("look-around") {
                RegexLiteralError::Lookaround
            } else {
                RegexLiteralError::Invalid(reason.to_owned())
            }
        })
}
