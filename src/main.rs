//! The `shipnotes` command.

use std::io::{self, Write as _};
use std::process::ExitCode;

/// What the command prints until it has features.
const NOTICE: &str = concat!(
    "shipnotes ",
    env!("CARGO_PKG_VERSION"),
    ": the Rust version is not implemented yet"
);

/// Prints the notice, and fails so that no script takes the run for a success.
fn main() -> io::Result<ExitCode> {
    writeln!(io::stderr(), "{NOTICE}")?;
    Ok(ExitCode::FAILURE)
}
