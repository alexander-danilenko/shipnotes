//! The command line: reads the arguments, connects the other modules and runs the command.
//!
//! The notes, `--help` and `--version` go to stdout. Every message goes to the [`Console`], which is stderr, so that a
//! pipe gets only what the user asked for.

use std::ffi::OsString;
use std::io;
use std::path::PathBuf;

use thiserror::Error;
use tokio::task::{self, JoinError};

mod args;
mod clock;
mod console;
mod generate;
mod inputs;
mod output;
mod render;
mod tickets;

pub use console::{Console, wants_color};

use args::Command;

use crate::render::{json, markdown};
use crate::{config, git, jira};

/// How a command ended when nothing went wrong.
#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum Outcome {
    /// The command did its work.
    Success,
    /// The notes are written, but they have gate failures, so the release must stop.
    GateFailed,
}

/// Why a command failed. Some of these have a cause, so print the whole chain.
#[derive(Debug, Error)]
pub enum Error {
    /// The arguments are wrong. The text tells how to use the command.
    #[error("{0}")]
    Usage(String),
    /// The feature is part of version 2, but this build does not have it.
    #[error("{0} is not available yet in this version of shipnotes")]
    NotAvailable(&'static str),
    /// The current folder is unknown.
    #[error("could not find the current folder")]
    CurrentFolder(#[source] io::Error),
    /// The config cannot be used.
    #[error(transparent)]
    Config(#[from] config::Error),
    /// A value in the config names no usable repository or ref. The message does not show it, because it can be a URL
    /// with a password.
    #[error("could not use {key}: write {expected}")]
    ConfigValue {
        /// The config key.
        key: &'static str,
        /// What the value looks like.
        expected: &'static str,
    },
    /// The preprocessor promises links to pages that exist, so a warning is not enough.
    #[error("the preprocessor github_markdown_links needs a repository on github.com, but {0}")]
    NeedsGithub(String),
    /// Git gave no answer.
    #[error(transparent)]
    Git(#[from] git::Error),
    /// Jira gave no tickets.
    #[error(transparent)]
    Jira(#[from] jira::Error),
    /// The start of the range names no commit.
    #[error("could not find the commit {0:?} in this repository: check the name, or fetch it first")]
    UnknownCommit(String),
    /// The search for references did not compile.
    #[error("could not change the references in the commits into links")]
    Links(#[from] regex::Error),
    /// The template failed on the notes.
    #[error("could not write the notes with markdown.template")]
    Template(#[from] markdown::Error),
    /// The template of `--template` failed on the notes.
    #[error("could not write the notes with the template {file}")]
    TemplateFile {
        /// The file, or `stdin`.
        file: String,
        /// What is wrong.
        source: markdown::Error,
    },
    /// The template of `--template` has no text.
    #[error("the template {0} is empty")]
    EmptyTemplate(String),
    /// An input of `shipnotes render` could not be read.
    #[error("could not read {input}")]
    ReadInput {
        /// The file, or `stdin`.
        input: String,
        /// What the operating system says.
        source: io::Error,
    },
    /// The input of `shipnotes render` is not usable.
    #[error("could not use {input}")]
    SavedNotes {
        /// The file, or `stdin`.
        input: String,
        /// What is wrong.
        source: json::ReadError,
    },
    /// The notes could not become JSON.
    #[error("could not write the notes as JSON")]
    Json(#[from] serde_json::Error),
    /// The output file could not be written.
    #[error("could not write {}", path.display())]
    WriteFile {
        /// The file.
        path: PathBuf,
        /// What the operating system says.
        source: io::Error,
    },
    /// Stdout could not be written.
    #[error("could not write to stdout")]
    WriteStdout(#[source] io::Error),
    /// A part of the run panicked.
    #[error("a part of the run crashed: this is a bug in shipnotes")]
    Crashed(#[from] JoinError),
    /// The user or the system stopped the run.
    #[error("stopped by a signal before the run was complete")]
    Interrupted,
    /// The run cannot listen for Ctrl-C.
    #[error("could not listen for Ctrl-C")]
    Signal(#[source] io::Error),
}

/// Runs the command that `arguments` ask for. They do not include the name of the program.
///
/// Ctrl-C and `SIGTERM` stop the run. This also ends the git processes, because each one is killed when nothing waits
/// for it.
///
/// # Errors
///
/// Fails when the arguments or the config are wrong, when git or Jira fails, when the notes cannot be written, and when
/// a signal stops the run.
pub async fn run(arguments: impl IntoIterator<Item = OsString>, console: &mut Console<'_>) -> Result<Outcome, Error> {
    let arguments = match args::parse(arguments) {
        Ok(arguments) => arguments,
        Err(error) if error.use_stderr() => {
            let text = error.to_string();
            return Err(Error::Usage(text.trim_start_matches("error: ").trim_end().to_owned()));
        }
        Err(help_or_version) => {
            output::write_stdout(help_or_version.to_string()).await?;
            return Ok(Outcome::Success);
        }
    };
    let command = async {
        match arguments.command {
            None => generate::run(arguments.run, &arguments.overrides, console).await,
            Some(Command::Init { .. }) => Err(Error::NotAvailable("`shipnotes init`")),
            Some(Command::Render(options)) => render::run(options, &arguments.overrides, console).await,
        }
    };
    tokio::select! {
        // In this order. Ctrl-C can also end git, and a run that goes on without its answer can write wrong notes.
        biased;
        signal = stop_signal() => Err(signal.map_or_else(Error::Signal, |()| Error::Interrupted)),
        outcome = command => outcome,
    }
}

/// Does `work` on its own thread, so that a signal can stop the run while the work goes on or waits. A signal has no
/// effect on slow work outside it, because the run only looks for signals where it has an `await`.
async fn on_own_thread<T: Send + 'static>(work: impl FnOnce() -> T + Send + 'static) -> Result<T, Error> {
    Ok(task::spawn_blocking(work).await?)
}

/// Waits for Ctrl-C or `SIGTERM`. Windows has only Ctrl-C.
async fn stop_signal() -> io::Result<()> {
    #[cfg(unix)]
    let terminated = async {
        use tokio::signal::unix::{SignalKind, signal};

        signal(SignalKind::terminate())?.recv().await;
        Ok(())
    };
    #[cfg(not(unix))]
    let terminated = std::future::pending();
    tokio::select! {
        result = tokio::signal::ctrl_c() => result,
        result = terminated => result,
    }
}
