//! Release notes from git history, as Markdown or JSON.
//!
//! This is the Rust version of shipnotes, in progress beside the released Go version. `ARCHITECTURE.md` lists the
//! modules this crate gets and the layering rule that `tests/layering.rs` checks.

pub mod cli;
pub mod commit;
pub mod config;
pub mod git;
pub mod issue;
pub mod jira;
pub mod notes;
pub mod render;
pub mod routing;
