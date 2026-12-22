//! The messages for the user.

use std::ffi::OsStr;
use std::io::Write;

#[cfg(test)]
mod tests;

/// Tells whether messages get colours: only in a terminal, and not when `NO_COLOR` has a value.
///
/// See <https://no-color.org>.
#[must_use]
pub fn wants_color(is_terminal: bool, no_color: Option<&OsStr>) -> bool {
    is_terminal && no_color.is_none_or(OsStr::is_empty)
}

/// Writes messages, one line or more at a time.
///
/// A message that cannot be written is not an error, because the notes matter more than the messages.
pub struct Console<'a> {
    /// Where the messages go, normally stderr.
    out: &'a mut dyn Write,
    /// Whether to write the ANSI codes for colours.
    is_colored: bool,
    /// Whether every write worked until now. After a failed one, nobody reads the messages.
    is_open: bool,
}

impl<'a> Console<'a> {
    /// Writes the messages to `out`.
    pub fn new(out: &'a mut dyn Write, is_colored: bool) -> Self {
        Self {
            out,
            is_colored,
            is_open: true,
        }
    }

    /// Writes the title of a run.
    pub fn header(&mut self) {
        self.line("36", "🚀 Release Notes Generator");
        self.note("━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━");
    }

    /// Writes the good result of a run, in green.
    pub fn success(&mut self, message: &str) {
        self.line("32", message);
    }

    /// Writes an error, in red.
    pub fn failure(&mut self, message: &str) {
        self.line("31", message);
    }

    /// Writes a warning, in yellow.
    pub fn warn(&mut self, message: &str) {
        self.line("33", &format!("⚠️  {message}"));
    }

    /// Writes a detail, in a weak colour.
    pub fn note(&mut self, message: &str) {
        self.line("2", message);
    }

    /// Writes a message in the colour with this ANSI code.
    fn line(&mut self, code: &str, message: &str) {
        if !self.is_open {
            return;
        }
        let written = if self.is_colored {
            writeln!(self.out, "\x1b[{code}m{message}\x1b[0m")
        } else {
            writeln!(self.out, "{message}")
        };
        self.is_open = written.is_ok();
    }
}
