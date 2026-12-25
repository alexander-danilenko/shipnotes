//! Reads commits, refs and remotes with the `git` command, which respects the SSH and credential setup of the user.

use std::io;
use std::path::PathBuf;

mod command;
mod github_index;
mod log;
mod refs;
mod remote;
mod shipped;

pub use github_index::GithubIndex;
pub use refs::{Tag, is_ref_name};
pub use remote::parse_github_spec;

/// A git repository on disk. Every method starts at least one git process, so it needs a `tokio` runtime with I/O.
#[derive(Debug, Clone)]
pub struct Repository {
    /// The folder that git runs in.
    dir: PathBuf,
}

impl Repository {
    /// Reads the repository that has `dir` in it.
    pub fn new(dir: impl Into<PathBuf>) -> Self {
        Self { dir: dir.into() }
    }

    /// Runs `git` with `arguments` in this repository and returns what it prints.
    async fn git(&self, arguments: &[&str]) -> Result<String, Error> {
        command::output(command::git(&self.dir, arguments)).await
    }
}

/// Why git gave no answer.
#[derive(Debug, thiserror::Error)]
pub enum Error {
    /// The process did not start, or its output could not be read. The message leaves the cause to the chain of errors.
    #[error("could not run {program}: check that it is installed and that the repository folder exists")]
    Run {
        /// The name of the program.
        program: String,
        /// What the operating system says.
        source: io::Error,
    },
    /// The process ended with an error.
    #[error("{command} failed: {reason}")]
    Failed {
        /// The program and its subcommand, such as `git log`.
        command: String,
        /// The exit code. A process that a signal ended has none.
        code: Option<i32>,
        /// What the program wrote to stderr, or the exit status when it wrote nothing.
        reason: String,
    },
    /// The start of the range has a shape that is never given to git.
    #[error("invalid range start {0:?}: use HEAD, HEAD~N, 7 to 40 hex characters, or a branch or tag name")]
    InvalidRangeStart(String),
    /// The name of the remote has a shape that is never given to git. The message does not show it, because it can be a
    /// URL with a password.
    #[error("invalid git remote name: set git.remote to a name such as \"origin\", not to a URL")]
    InvalidRemote,
    /// The range has no default start.
    #[error("no release tag on the remote is reachable from HEAD: pass a ref or set git.last_ref")]
    NoReleaseTag,
}

#[cfg(test)]
mod tests;
