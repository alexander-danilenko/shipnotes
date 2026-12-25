//! Release notes from git history, as Markdown or JSON.
//!
//! The crate exists for the `shipnotes` command, so its API is not stable. `ARCHITECTURE.md` explains the modules and
//! the layering rule that `tests/layering.rs` checks.

pub mod cli;
pub mod commit;
pub mod config;
pub mod git;
pub mod issue;
pub mod jira;
pub mod notes;
pub mod render;
pub mod routing;
