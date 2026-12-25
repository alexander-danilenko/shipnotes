//! Reads the commits of the range, together with the evidence that a change already went out.

use std::collections::BTreeMap;

use super::{Error, Repository, command, is_ref_name, refs, shipped};
use crate::commit::Commit;

/// The start of every `git log` call. The options undo user settings that change the output.
const LOG: [&str; 4] = ["log", "--no-color", "--no-show-signature", "--encoding=UTF-8"];

/// One commit per record, which `-z` ends with a NUL byte. No message can have one, so no message can fake a commit.
const RECORDS: [&str; 2] = ["-z", "--format=%H%n%an%n%B"];

/// Undoes the one user setting that has no option. Without the space of an empty context line, `git patch-id` can end a
/// patch too early, and different changes get the same id.
const PATCH_CONFIG: [&str; 2] = ["-c", "diff.suppressBlankEmpty=false"];

/// One patch per commit, for `git patch-id`. Context lines are part of the id, and it reads only the short form of a
/// submodule update, so the settings of the user for these would hide copies.
const PATCHES: [&str; 6] = [
    "--patch",
    "--unified=3",
    "--inter-hunk-context=0",
    "--submodule=short",
    "--ignore-submodules=none",
    "--format=commit %H",
];

impl Repository {
    /// Lists the commits after `range_start` up to `HEAD`, oldest first, with their shipped evidence.
    ///
    /// `shipped_ref` is the branch or tag that has the released work. Missing evidence is not an error: a commit stays
    /// new work when `shipped_ref` is absent or not usable, or when git cannot compare the patches.
    ///
    /// # Errors
    ///
    /// Fails when `range_start` cannot be a ref, or when git cannot read the range.
    pub async fn log(&self, range_start: &str, shipped_ref: Option<&str>) -> Result<Vec<Commit>, Error> {
        if !refs::is_range_start(range_start) {
            return Err(Error::InvalidRangeStart(range_start.to_owned()));
        }
        let range = format!("{range_start}..HEAD");
        let shipped_ref = shipped_ref.unwrap_or_default();
        let oldest_first = ["--reverse", range.as_str()];
        let (mut commits, copies, patches) = tokio::try_join!(
            self.commits(&oldest_first),
            async { Ok(self.copies_on(shipped_ref).await) },
            async { Ok(self.same_patches(&range).await) },
        )?;

        let mut evidence = shipped::evidence(&commits, shipped_ref, &copies, &patches);
        for commit in &mut commits {
            commit.shipped_evidence = evidence.remove(&commit.hash).unwrap_or_default();
        }
        Ok(commits)
    }

    /// Lists the commits that `git log` selects with `arguments`, without evidence.
    async fn commits(&self, arguments: &[&str]) -> Result<Vec<Commit>, Error> {
        // The last `--` says that no argument is a file, also when a file has the name of a ref.
        let arguments = [&LOG[..], &RECORDS, arguments, &["--"]].concat();
        Ok(self.git(&arguments).await?.split('\0').filter_map(parse).collect())
    }

    /// Lists the commits on `shipped_ref` that can have a cherry-pick trailer. It reads the whole history, because a
    /// copy can be older than the range.
    async fn copies_on(&self, shipped_ref: &str) -> Vec<Commit> {
        if !is_ref_name(shipped_ref) {
            return Vec::new();
        }
        self.commits(&["--grep=cherry picked from commit", shipped_ref])
            .await
            .unwrap_or_default()
    }

    /// Groups the hashes of the commits in `range` that make the same change. A merge or an empty commit has no patch,
    /// so it is in no group.
    async fn same_patches(&self, range: &str) -> Vec<Vec<String>> {
        let patches = [&PATCH_CONFIG[..], &LOG, &PATCHES, &[range, "--"]].concat();
        let printed = command::pipe(
            command::git(&self.dir, &patches),
            command::git(&self.dir, &["patch-id", "--stable"]),
        )
        .await
        .unwrap_or_default();

        let mut groups: BTreeMap<&str, Vec<String>> = BTreeMap::new();
        for (patch_id, hash) in printed.lines().filter_map(|line| line.split_once(' ')) {
            groups.entry(patch_id).or_default().push(hash.to_owned());
        }
        groups.into_values().collect()
    }
}

/// Reads one record of `git log`. The text after the last record is empty and gives `None`.
fn parse(record: &str) -> Option<Commit> {
    let (hash, rest) = record.split_once('\n')?;
    let (author, message) = rest.split_once('\n')?;
    let message = message.trim();

    let mut authors: Vec<String> = Vec::new();
    for name in [author.trim()].into_iter().chain(message.lines().filter_map(co_author)) {
        if !name.is_empty() && !authors.iter().any(|known| known == name) {
            authors.push(name.to_owned());
        }
    }
    Some(Commit {
        hash: hash.to_owned(),
        authors,
        topic: message.lines().next().unwrap_or_default().trim().to_owned(),
        message: message.to_owned(),
        shipped_evidence: Vec::new(),
    })
}

/// Returns the name in a `Co-authored-by: Name <email>` line. The email is optional.
fn co_author(line: &str) -> Option<&str> {
    let (key, value) = line.trim().split_once(": ")?;
    if !key.eq_ignore_ascii_case("Co-authored-by") {
        return None;
    }
    let Some((name, email)) = value.split_once('<') else {
        return Some(value.trim());
    };
    let email = email.strip_suffix('>')?;
    (!email.is_empty() && !email.contains('>')).then(|| name.trim())
}

#[cfg(test)]
mod tests;
