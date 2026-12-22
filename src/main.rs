//! The `shipnotes` command.

use std::env;
use std::io::{self, IsTerminal as _};
use std::process::ExitCode;

use anyhow::Context as _;
use shipnotes::cli::{self, Console, Outcome, wants_color};

/// Runs the command. The exit codes are a contract: 0 is success, 1 is any error, and 2 means that the notes were
/// written but the release gate failed.
fn main() -> ExitCode {
    let mut stderr = io::stderr();
    let is_colored = wants_color(stderr.is_terminal(), env::var_os("NO_COLOR").as_deref());
    let mut console = Console::new(&mut stderr, is_colored);
    match run(&mut console) {
        Ok(Outcome::Success) => ExitCode::SUCCESS,
        Ok(Outcome::GateFailed) => ExitCode::from(2),
        Err(error) => {
            // This form adds the causes, for example that git was not found.
            console.failure(&format!("💥 {error:#}"));
            ExitCode::FAILURE
        }
    }
}

/// Starts the async runtime and hands over to the library.
fn run(console: &mut Console<'_>) -> anyhow::Result<Outcome> {
    let runtime = tokio::runtime::Builder::new_current_thread()
        .enable_all()
        .build()
        .context("could not start the async runtime")?;
    let result = runtime.block_on(cli::run(env::args_os().skip(1), console));
    // After Ctrl-C, a write to a pipe that nobody reads can still wait. Do not wait for it.
    runtime.shutdown_background();
    Ok(result?)
}
