//! Tells which pull requests and commits exist on GitHub, with git alone.

use std::collections::{BTreeMap, BTreeSet};

use super::{Error, Repository, refs};

/// What the GitHub repository of a clone has.
#[derive(Debug)]
pub struct GithubIndex {
    /// The clone.
    repository: Repository,
    /// The remote of the clone that points at the GitHub repository, if any.
    remote: Option<&'static str>,
    /// The web page of the GitHub repository, which git can read too.
    url: String,
}

impl GithubIndex {
    /// Prepares the index of the GitHub repository at `base_url`, such as `https://github.com/acme/widgets`.
    pub async fn new(repository: Repository, base_url: &str) -> Self {
        Self {
            remote: repository.remote_for(base_url).await,
            repository,
            url: base_url.to_owned(),
        }
    }

    /// Lists the number of every pull request, open or closed. It uses the network.
    ///
    /// # Errors
    ///
    /// Fails when git cannot read the repository, so that a network problem does not look like "no pull requests".
    pub async fn pull_requests(&self) -> Result<BTreeSet<u64>, Error> {
        // The remote can have an SSH URL that works where the web page asks for a password.
        let target = self.remote.unwrap_or(&self.url);
        let refs = self
            .repository
            .git(&["ls-remote", "--", target, "refs/pull/*/head"])
            .await?;
        Ok(refs
            .lines()
            .filter_map(|line| line.split_once("\trefs/pull/")?.1.strip_suffix("/head")?.parse().ok())
            .collect())
    }

    /// Returns the full hash for each of `hashes` that names a commit on GitHub.
    ///
    /// Only a fetched branch of the remote shows what GitHub has. So a commit that is not fetched is left out, as is an
    /// unknown or ambiguous hash, and without a remote the result is empty.
    pub async fn commits(&self, hashes: &[&str]) -> BTreeMap<String, String> {
        let mut found = BTreeMap::new();
        let Some(remote) = self.remote else {
            return found;
        };
        let branches = format!("refs/remotes/{remote}/");
        // shortcut: two processes for each hash, one after the other. Ask for all hashes at once when that is slow.
        for hash in hashes.iter().filter(|hash| refs::is_hash(hash)) {
            if let Ok(Some(full)) = self.repository.resolve_commit(hash).await
                && let Ok(branch) = self
                    .repository
                    .git(&["for-each-ref", "--count=1", "--contains", &full, &branches])
                    .await
                && !branch.is_empty()
            {
                found.insert((*hash).to_owned(), full);
            }
        }
        found
    }
}

#[cfg(test)]
mod tests;
