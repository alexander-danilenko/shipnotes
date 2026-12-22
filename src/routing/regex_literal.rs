//! Reads the `/pattern/flags` notation that every regex in the config uses.

use regex::{Regex, RegexBuilder};
use thiserror::Error;

#[cfg(test)]
mod tests;

/// Why a regex literal cannot be used.
#[derive(Debug, Error)]
pub enum RegexLiteralError {
    /// The text is not between slashes.
    #[error("regex {0:?} must be written as /pattern/flags, for example /^fix/i")]
    NotDelimited(String),
    /// The pattern is empty, which is never what a condition means.
    #[error("regex {0:?} has an empty pattern, which matches everything")]
    Empty(String),
    /// A flag is not one of `i`, `m` and `s`.
    #[error("regex {literal:?} has unknown flag {flag:?}; allowed flags are i, m and s")]
    UnknownFlag {
        /// The whole literal.
        literal: String,
        /// The first flag that is not known.
        flag: char,
    },
    /// The pattern uses `(?=`, `(?!`, `(?<=` or `(?<!`, which the regex engine does not have.
    #[error(
        "regex {0:?} uses lookahead or lookbehind, which is not supported; \
        in a routing rule, put the pattern to exclude under `not`"
    )]
    Lookaround(String),
    /// The regex engine rejects the pattern.
    #[error("regex {literal:?} is invalid: {reason}")]
    Invalid {
        /// The whole literal.
        literal: String,
        /// What the engine says. It is in the message, so it is not a source.
        reason: regex::Error,
    },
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
        return Err(RegexLiteralError::NotDelimited(literal.to_owned()));
    };
    if pattern.is_empty() {
        return Err(RegexLiteralError::Empty(literal.to_owned()));
    }
    if let Some(flag) = flags.chars().find(|flag| !"ims".contains(*flag)) {
        return Err(RegexLiteralError::UnknownFlag {
            literal: literal.to_owned(),
            flag,
        });
    }
    RegexBuilder::new(pattern)
        .case_insensitive(flags.contains('i'))
        .multi_line(flags.contains('m'))
        .dot_matches_new_line(flags.contains('s'))
        .build()
        .map_err(|reason| {
            // The engine's own message does not say what to do instead.
            if ["(?=", "(?!", "(?<=", "(?<!"]
                .iter()
                .any(|start| pattern.contains(start))
            {
                RegexLiteralError::Lookaround(literal.to_owned())
            } else {
                RegexLiteralError::Invalid {
                    literal: literal.to_owned(),
                    reason,
                }
            }
        })
}
