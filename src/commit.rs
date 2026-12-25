//! A git commit, the evidence that its change already went out, and the trailers that link it to other commits.

/// One git commit, reduced to what the release notes need.
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct Commit {
    /// The full hash.
    pub hash: String,
    /// The author and then the co-authors, without duplicates.
    pub authors: Vec<String>,
    /// The first line of the message.
    pub topic: String,
    /// The full message, with the topic.
    pub message: String,
    /// Why the change of this commit counts as already shipped. It is empty for new work.
    pub shipped_evidence: Vec<ShippedEvidence>,
}

/// One reason to say that the change of a commit already went out.
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct ShippedEvidence {
    /// How git showed it.
    pub method: EvidenceMethod,
    /// The full hash of the other commit that has the change.
    pub hash: String,
}

/// How git showed that a change already went out.
#[derive(Debug, Clone, PartialEq, Eq)]
pub enum EvidenceMethod {
    /// A commit on the shipped ref has a `cherry picked from commit` trailer that names this commit.
    ShippedRefTrailer {
        /// The shipped ref, such as `origin/main`.
        shipped_ref: String,
    },
    /// A `cherry picked from commit` trailer links this commit and another one in the range, in either direction.
    XTrailer,
    /// Another commit in the range has the same `git patch-id`, so it makes the same change.
    PatchId,
}

impl Commit {
    /// Tells whether any evidence says that the change already went out.
    #[must_use]
    pub fn is_already_shipped(&self) -> bool {
        !self.shipped_evidence.is_empty()
    }

    /// Lists the commits that this one is a copy of, as `git cherry-pick -x` wrote them. A copy of a copy names both.
    #[must_use]
    pub fn cherry_pick_sources(&self) -> Vec<&str> {
        hashes_after(&self.message, "(cherry picked from commit ", |rest| {
            rest.starts_with(')')
        })
    }

    /// Lists the commits that this one reverts, as `git revert` wrote them.
    #[must_use]
    pub fn reverted_commits(&self) -> Vec<&str> {
        hashes_after(&self.message, "This reverts commit ", |rest| {
            !rest.starts_with(|next: char| next.is_alphanumeric() || next == '_')
        })
    }
}

/// Returns the 7 characters of a full hash that people read.
#[must_use]
pub fn short_hash(hash: &str) -> &str {
    hash.get(..7).unwrap_or(hash)
}

/// Lists the hashes that follow `prefix` in `message`, without duplicates. `ends_well` checks the text after a hash.
///
/// Anyone who can land a commit controls this text, so only the shape that git writes counts as a hash.
fn hashes_after<'a>(message: &'a str, prefix: &str, ends_well: fn(&str) -> bool) -> Vec<&'a str> {
    let mut hashes = Vec::new();
    for text in message.split(prefix).skip(1) {
        let end = text
            .find(|digit| !matches!(digit, '0'..='9' | 'a'..='f'))
            .unwrap_or(text.len());
        let (hash, rest) = text.split_at(end);
        if (7..=40).contains(&hash.len()) && ends_well(rest) && !hashes.contains(&hash) {
            hashes.push(hash);
        }
    }
    hashes
}

#[cfg(test)]
mod tests;
