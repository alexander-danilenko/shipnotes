---
title: Cherry-picked work still listed as new in the release notes
date: 2026-09-02
last_updated: 2026-12-22
category: logic-errors
module: already-shipped-detection
problem_type: logic_error
component: infrastructure
symptoms:
  - Commits that shipped weeks ago are listed under their usual group (or "Outside Release") instead of the group the `already_shipped` routing rule names
  - The already-shipped group is absent entirely, and no warning says why
  - The same change appears twice, under two different hashes
root_cause: config_error
resolution_type: code_fix
severity: high
related_components:
  - development_workflow
tags: [cherry-pick, already-shipped, patch-id, git-adapter, silent-failure, shipped-ref]
---

# Cherry-picked work still listed as new in the release notes

## Problem

Work that was cherry-picked and released before the current range still reads as new work in the notes. Two independent causes give the same symptom, and neither says so. Already-shipped detection fails open, so "found nothing" and "configured wrong" look the same in the notes.

## Symptoms

- A commit that the team released weeks earlier is listed as new work: under the group of its type (`Fixes`, for example), or under `Outside Release` when its ticket is not on the release list.
- The group of an `already_shipped = true` rule (`Already shipped` in `templates/example.toml`) is absent, with no warning that says why.
- The same change shows twice, under two different hashes.

## What did not work

- **Trusting the inferred shipped ref.** Without `git.shipped_ref`, `Repository::default_branch` (`src/git/refs.rs`) reads `refs/remotes/origin/HEAD`. In the repository where this came up, `origin/HEAD` pointed at `origin/develop`, but the releases went out from `origin/master`. A ref *did* resolve, so the warning about a missing release branch never came. The scan read the wrong branch and found none of the about 150 cherry-pick trailers on `origin/master` (counted there at the time, not reproducible from this repository). This was the entire cause of the reported symptom. The detection code was correct and looked in a useless place.
- **Reading cherry-pick trailers only from the release branch.** That direction is right when the fix is cherry-picked *out* to a release branch: git writes `(cherry picked from commit ...)` on the copy, so the original in the range has nothing to inspect. It is wrong when the fix was made on the release branch *directly* and the development branch was merged in later. Then both copies are in one range, and only the original gets a flag.
- **Relying on the `-x` trailer alone.** A pick made in the GitHub web page has no trailer, so `Commit::cherry_pick_sources` (`src/commit.rs`) returns nothing for it, and there is no link to follow.
- **A test that cherry-picks onto a branch that did not move.** Without `-x`, the copy has the same parent, tree, message, author and time as the original, so git returns the *same commit object*. There is no duplicate to find, and the test fails for a reason that has nothing to do with the code. The branch must move first.
- **`git cherry` for the remaining gap.** It compares only the symmetric difference of two refs. When the range start is an ancestor of `HEAD`, as it is for `<ref>..HEAD`, the upstream side is empty and every commit comes back with a `+`.

## Solution

Two parts, and both are necessary.

**1. Name the branch that releases really go out from, and show the value in use.**

```bash
shipnotes <ref> --git.shipped_ref=origin/master   # or set git.shipped_ref in .shipnotes.toml
```

Each run now prints the shipped ref, and says when it was inferred (`shipped_ref` in `src/cli/inputs.rs`):

```text
Reading already released work from origin/develop, the default branch. Set git.shipped_ref to change it.
```

**2. Pair duplicate commits inside the range.**

`shipped::evidence` (`src/git/shipped.rs`) flags the commits that make the same change twice in `<ref>..HEAD`. It uses two kinds of evidence, which fail in different places:

- An `-x` trailer that names another commit *in the same range*. This link survives a pick that was changed around a merge conflict, where the content differs.
- An equal `git patch-id --stable` (`Repository::same_patches` in `src/git/log.rs`). The content is the only signal when the pick has no trailer.

Both members of a pair get the flag, not one. A merge commit has no patch of its own, so it can never pair with anything. A change that was reverted and then applied again also has the patch id of its first landing. So a group with the same patch id is left alone when a `This reverts commit ...` line in the range names one of its members: that is the history of a revert, not a copy.

## Why this works

Each copy of the change is its own commit, and routing decides each commit alone. With the usual rule (`already_shipped = true`, then `add_group` and `break`), a copy with the flag stops there. A copy without it falls through to the later rules and is listed as new work. So a flag on the original alone still shows the change as new.

Both signals compare commits inside the range, so nothing outside it has to be readable. Cause 1 needed no change to the detection, only the right ref and a way to see that it is wrong.

## Prevention

- **An inference that controls a feature must say what it found.** The old code warned only when *nothing* resolved. A valid but wrong guess was silent, and a feature that fails open has no other way to tell "no evidence" from "looked in the wrong place". `git.shipped_ref`, `github.repo` and the range start are all inferred from git, and the same trap waits for every future inference.
- **When already-shipped detection reports nothing, check the ref first, not the code.** Compare `git symbolic-ref --short refs/remotes/origin/HEAD` with the branch that releases ship from. The JSON output answers it too: `run.shipped_ref` names the ref and its `source` (`config`, `default_branch` or `none`), and `shipped_evidence` of each commit lists what flagged it. No evidence beside `source: default_branch` points straight at this failure.
- **In git tests, move the branch before you cherry-pick.** The test `both_copies_of_a_change_in_the_range_are_already_shipped` (`src/git/log/tests.rs`) covers a pick with `-x` and one without it on real `git`, and checks that the merge commit gets no flag.
- **User settings can change a patch id.** Settings such as `diff.context` hide copies or invent them, so `src/git/log.rs` undoes them for each call. A new git call that compares patches needs the same options.
- **Detection stays fail-open.** `Repository::copies_on` and `Repository::same_patches` return nothing on any error, so a ref that is missing or not readable never fails the run. That is deliberate: missing evidence does not prove a release. It is also why the printed line is necessary.
- **Known cost:** the patch ids need the full diff of the range. On a large repository this took 0.2 s for a release range of 32 commits, and **17.5 s** for the full history (measured with version 1, and git does this work). `Repository::log` runs its three reads at the same time, which does not help here, because this read is the longest.
- **Known gaps:** a copy *before* the range start without an `-x` trailer cannot be found, because that would need the patch ids of the whole history of the shipped ref. A trailer with a short hash matches nothing.

## Related

- `ARCHITECTURE.md` §9 has both decisions, "Read the cherry-pick link from the release branch" and "Pair up duplicate commits inside the range", with their limits.
- `CONCEPTS.md` defines **already shipped**, **shipped evidence** and **shipped ref**.
- The first design left out patch ids and two copies in one range, because the second case "never occurs in the target workflow". That assumption was wrong.
