//! Changes the references in the texts of the kept commits into Markdown links, in the finished notes.
//!
//! The domain cannot ask GitHub what exists. So [`Linker::github_candidates`] lists what to look up, and
//! [`Linker::link_github`] takes what was found.

use std::collections::{BTreeMap, BTreeSet};

use regex::{Captures, Regex};

use super::links::{commit_url, pull_request_url};
use super::model::ReleaseNotes;

/// Finds references and links them. It leaves the text of existing Markdown links and URLs alone.
#[derive(Debug)]
pub struct Linker {
    /// Matches what stays as it is: a Markdown link, or a word with a URL in it.
    linked: Regex,
    /// Matches a pull request such as `(#123)`, the form that GitHub writes into a squash merge.
    pull_request: Regex,
    /// Matches a word that can be the hash of a commit, in the form that git prints.
    hash: Regex,
}

/// What the kept commits mention and GitHub can have.
#[derive(Debug, Default, PartialEq, Eq)]
pub struct GithubCandidates<'a> {
    /// The numbers of the pull requests.
    pub pull_requests: BTreeSet<u64>,
    /// The words that look like a full or short commit hash.
    pub hashes: BTreeSet<&'a str>,
}

impl Linker {
    /// Prepares the search for references.
    ///
    /// # Errors
    ///
    /// Fails when a built-in pattern is wrong, which is a bug.
    pub fn new() -> Result<Self, regex::Error> {
        Ok(Self {
            linked: Regex::new(r"\[[^\]]*\]\([^)\s]*\)|\S*://\S*")?,
            pull_request: Regex::new(r"\(#[0-9]+\)")?,
            hash: whole_word("[0-9a-f]{7,40}")?,
        })
    }

    /// Lists the references in `notes` to look up on GitHub.
    #[must_use]
    pub fn github_candidates<'a>(&self, notes: &'a ReleaseNotes) -> GithubCandidates<'a> {
        let mut candidates = GithubCandidates::default();
        let texts = notes.commits.values().flat_map(|commit| [&commit.topic, &commit.body]);
        for part in texts.flat_map(|text| self.linked.split(text)) {
            let numbers = self.pull_request.find_iter(part);
            candidates
                .pull_requests
                .extend(numbers.filter_map(|found| pull_request_number(found.as_str())));
            candidates
                .hashes
                .extend(self.hash.find_iter(part).map(|found| found.as_str()));
        }
        candidates
    }

    /// Links the pull requests in `pull_requests`, and the hashes in `commits`, which gives the full hash of each.
    pub fn link_github(
        &self,
        notes: &mut ReleaseNotes,
        pull_requests: &BTreeSet<u64>,
        commits: &BTreeMap<String, String>,
    ) {
        let repository_url = Some(notes.repository_url.as_str());
        for commit in notes.commits.values_mut() {
            for text in [&mut commit.topic, &mut commit.body] {
                *text = self.link(text, &self.pull_request, |reference| {
                    let number = pull_request_number(reference).filter(|number| pull_requests.contains(number))?;
                    Some(pull_request_url(repository_url, number))
                });
                *text = self.link(text, &self.hash, |hash| {
                    Some(commit_url(repository_url, commits.get(hash)?))
                });
            }
        }
    }

    /// Links the ticket keys that each commit carries, in upper or lower case. Other words that look like a key stay
    /// as they are.
    ///
    /// Call it after [`Self::link_github`], because a pattern of the user can find a key inside `(#123)`.
    ///
    /// # Errors
    ///
    /// Fails when the keys of a commit are too long to search for.
    pub fn link_tickets(&self, notes: &mut ReleaseNotes) -> Result<(), regex::Error> {
        for commit in notes.commits.values_mut().filter(|commit| !commit.tickets.is_empty()) {
            let keys: Vec<String> = commit.tickets.iter().map(|key| regex::escape(key)).collect();
            let keys = whole_word(&format!("(?i:{})", keys.join("|")))?;
            for text in [&mut commit.topic, &mut commit.body] {
                *text = self.link(text, &keys, |key| {
                    Some(notes.tickets.get(&key.to_uppercase())?.url.clone())
                });
            }
        }
        Ok(())
    }

    /// Links each `reference` in `text` that has a URL and is not in a link yet.
    fn link(&self, text: &str, reference: &Regex, url: impl Fn(&str) -> Option<String>) -> String {
        let mut links = self.linked.find_iter(text);
        let mut result = String::with_capacity(text.len());
        // One link follows each part except the last.
        for part in self.linked.split(text) {
            result += &reference.replace_all(part, |found: &Captures<'_>| {
                let found = &found[0];
                url(found).map_or_else(|| found.to_owned(), |url| format!("[{found}]({url})"))
            });
            result += links.next().map_or("", |link| link.as_str());
        }
        result
    }
}

/// Compiles `pattern` so that it matches only whole words. The boundaries are ASCII, as in v1: a key between letters of
/// a language without spaces is still found.
fn whole_word(pattern: &str) -> Result<Regex, regex::Error> {
    Regex::new(&format!(r"(?-u:\b)(?:{pattern})(?-u:\b)"))
}

/// Returns the number in `(#123)`. A number that is too large is no real pull request.
fn pull_request_number(reference: &str) -> Option<u64> {
    reference.trim_matches(['(', '#', ')']).parse().ok()
}

#[cfg(test)]
mod tests;
