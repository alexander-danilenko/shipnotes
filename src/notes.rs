//! The release notes: the facts a run gathered, in the shape every output format reads.
//!
//! [`build()`] is a pure function. The caller finds the ticket keys with [`TicketPatterns::keys_of_all`], loads those
//! tickets and runs the filter query, and then gives it everything at once.

pub mod model;

mod builder;
mod links;
mod markdown_links;
mod tickets;

pub use builder::{Settings, build};
pub use markdown_links::{GithubCandidates, Linker};
pub use tickets::{Jira, ProjectName, TicketPatterns};
