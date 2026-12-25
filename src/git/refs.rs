//! Checks and resolves the names of commits, branches and tags.
//!
//! A name from a user reaches git only after a check here. No accepted name starts with `-`, so git cannot read one as
//! an option. The hashes that git prints need no check.

use super::{Error, Repository};

/// A release tag on the remote.
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct Tag {
    /// The name, such as `v1.2.0`.
    pub name: String,
    /// The hash of the object that the tag names. It works as the start of a range even when the tag itself was never
    /// fetched.
    pub hash: String,
}

/// Tells whether `name` can be a branch, a tag or a remote. It applies the rules of `git check-ref-format` to a smaller
/// set of characters.
#[must_use]
pub fn is_ref_name(name: &str) -> bool {
    name.starts_with(|first: char| first.is_ascii_alphanumeric())
        && name.chars().all(|c| c.is_ascii_alphanumeric() || "._/-".contains(c))
        && !name.contains("..")
        && !name.ends_with('.')
        && name
            .split('/')
            .all(|part| !part.is_empty() && !part.starts_with('.') && part.strip_suffix(".lock").is_none())
}

/// Tells whether `reference` can start the range: a branch, a tag, or `HEAD` or a hash with an optional `~N`.
pub(super) fn is_range_start(reference: &str) -> bool {
    let is_ancestor = reference.split_once('~').is_some_and(|(commit, generations)| {
        (commit == "HEAD" || is_hash(commit))
            && !generations.is_empty()
            && generations.bytes().all(|digit| digit.is_ascii_digit())
    });
    // HEAD and a plain hash have the shape of a branch name too.
    is_ancestor || is_ref_name(reference)
}

/// Tells whether `text` can be a full or a shortened commit hash.
pub(super) fn is_hash(text: &str) -> bool {
    (7..=40).contains(&text.len()) && text.bytes().all(|digit| digit.is_ascii_hexdigit())
}

impl Repository {
    /// Returns the full hash of the commit that `reference` names, or `None` when there is no such commit. A tag gives
    /// its commit.
    ///
    /// # Errors
    ///
    /// Fails when `reference` cannot start a range, or when git cannot look, such as outside a repository.
    pub async fn resolve_commit(&self, reference: &str) -> Result<Option<String>, Error> {
        if !is_range_start(reference) {
            return Err(Error::InvalidRangeStart(reference.to_owned()));
        }
        let commit = format!("{reference}^{{commit}}");
        match self.git(&["rev-parse", "--verify", "--quiet", &commit]).await {
            Ok(hash) => Ok(Some(hash.trim().to_owned())),
            Err(Error::Failed { code: Some(1), .. }) => Ok(None),
            Err(error) => Err(error),
        }
    }

    /// Returns the default branch of `origin`, such as `origin/main`, as `git clone` recorded it.
    pub async fn default_branch(&self) -> Option<String> {
        let branch = self
            .git(&["symbolic-ref", "--quiet", "--short", "refs/remotes/origin/HEAD"])
            .await
            .ok()?;
        Some(branch.trim().to_owned()).filter(|name| is_ref_name(name))
    }

    /// Finds the last release that `HEAD` has in it: the tag with the highest version on `remote` whose commit is an
    /// ancestor of `HEAD`. Without a `remote` it asks the first one of the repository.
    ///
    /// # Errors
    ///
    /// Fails when there is no remote or no such tag, when `remote` cannot be a name, or when git cannot read the tags.
    pub async fn newest_reachable_tag(&self, remote: Option<&str>) -> Result<Tag, Error> {
        let remote = match remote {
            Some(name) => name.to_owned(),
            None => self.first_remote().await?,
        };
        if !is_ref_name(&remote) {
            return Err(Error::InvalidRemote);
        }
        let tags = self
            .git(&["ls-remote", "--tags", "--refs", "--sort=-v:refname", "--", &remote])
            .await?;
        for (hash, name) in tags.lines().filter_map(|line| line.split_once("\trefs/tags/")) {
            // This also fails for a tag whose commit was never fetched, and HEAD cannot have that one in it.
            if self.git(&["merge-base", "--is-ancestor", hash, "HEAD"]).await.is_ok() {
                return Ok(Tag {
                    name: name.to_owned(),
                    hash: hash.to_owned(),
                });
            }
        }
        Err(Error::NoReleaseTag)
    }

    /// Returns the first remote that `git remote` lists.
    async fn first_remote(&self) -> Result<String, Error> {
        let remotes = self.git(&["remote"]).await?;
        remotes.lines().next().map(str::to_owned).ok_or(Error::NoReleaseTag)
    }
}

#[cfg(test)]
mod tests;
