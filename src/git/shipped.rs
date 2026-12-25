//! Finds the commits of a range whose change already went out.
//!
//! A fix can ship ahead of the range in two ways. It is cherry-picked to the release branch: git writes the trailer on
//! the copy there, so nothing in the range shows it. Or it is made on the release branch, and the development branch is
//! merged later: then both copies are in the range.

use std::collections::{BTreeMap, HashMap, HashSet};

use crate::commit::{Commit, EvidenceMethod, ShippedEvidence};

/// Returns the evidence for each commit of the range that has some, by the hash of the commit.
///
/// `copies` are the commits on `shipped_ref` whose trailers say what they were copied from. Each group in
/// `same_patches` has the hashes of the commits that make the same change.
///
/// A trailer with a short hash matches nothing.
pub(super) fn evidence(
    range: &[Commit],
    shipped_ref: &str,
    copies: &[Commit],
    same_patches: &[Vec<String>],
) -> BTreeMap<String, Vec<ShippedEvidence>> {
    let positions: HashMap<&str, usize> = range
        .iter()
        .enumerate()
        .map(|(position, commit)| (commit.hash.as_str(), position))
        .collect();
    let mut found: BTreeMap<String, Vec<ShippedEvidence>> = BTreeMap::new();
    let mut add = |hash: &str, method: EvidenceMethod, other: &str| {
        found.entry(hash.to_owned()).or_default().push(ShippedEvidence {
            method,
            hash: other.to_owned(),
        });
    };

    for copy in copies {
        for source in copy.cherry_pick_sources() {
            let shipped_ref = shipped_ref.to_owned();
            add(source, EvidenceMethod::ShippedRefTrailer { shipped_ref }, &copy.hash);
        }
    }

    // This link survives a cherry-pick that had to change around a conflict. Every copy gets evidence, because each one
    // is listed on its own.
    for copy in range {
        for source in copy.cherry_pick_sources() {
            if positions.contains_key(source) {
                add(&copy.hash, EvidenceMethod::XTrailer, source);
                add(source, EvidenceMethod::XTrailer, &copy.hash);
            }
        }
    }

    // A reapplied change has the patch of the original, but the revert between them means that it did not ship twice.
    let reverted: HashSet<&str> = range.iter().flat_map(Commit::reverted_commits).collect();
    for group in same_patches {
        if group.iter().any(|hash| reverted.contains(hash.as_str())) {
            continue;
        }
        let in_range_order: BTreeMap<usize, &String> = group
            .iter()
            .filter_map(|hash| Some((*positions.get(hash.as_str())?, hash)))
            .collect();
        for hash in in_range_order.values() {
            for other in in_range_order.values().filter(|other| *other != hash) {
                add(hash, EvidenceMethod::PatchId, other);
            }
        }
    }
    found
}

#[cfg(test)]
mod tests;
