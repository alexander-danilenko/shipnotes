---
title: Cherry-picked work still listed as new in the release notes
date: 2026-09-02
last_updated: 2026-12-10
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

Work that was cherry-picked and released ahead of the current range still read as new work in the generated notes. It surfaced in v0.x, where it landed under "Extra (not in release list)" instead of "Already shipped"; from 1.0.0 the same failure lands the commit in whatever group its other routing rules pick. Two independent causes produce the same symptom, and neither announces itself — already-shipped detection fails open, so "found nothing" and "misconfigured" look identical in the output.

## Symptoms

- A commit the team released weeks earlier is listed as new work: under its type's group (`Fixes`, say), or under `Outside Release` when its ticket is not on the release list. In v0.x it was listed under `## Extra (not in release list)`.
- The group an `already_shipped: true` routing rule adds commits to (`Already shipped` in `templates/example.config_template.yml`) is absent entirely, with no warning explaining the absence.
- The same change shows twice, under two different hashes.

## What Didn't Work

- **Trusting the inferred shipped ref** (`git.shipped_ref`; `--shipped-ref` before 1.0.0). The cli resolver's shipped-ref step (`internal/cli/resolver.service.go`) falls back to `git.InferDefaultBranchRef` (`internal/infrastructure/git/remote.go`), which reads `refs/remotes/origin/HEAD`. On the downstream repository where this surfaced, `origin/HEAD` pointed at `origin/develop` while releases went out from `origin/master`. A ref *did* resolve, so the "no release branch found" warning never fired; the scan simply read the wrong branch and found none of the ~150 cherry-pick trailers sitting on `origin/master` (counted there at the time; not reproducible from this repository). This was the entire cause of the reported symptom — the detection code was correct and pointed somewhere useless.
- **Reading cherry-pick trailers only from the release branch.** That direction is right when the fix is cherry-picked *out* to a release branch: git writes `(cherry picked from commit …)` on the copy, so the original arriving in the range carries nothing to inspect. It is wrong when the fix was applied to the release branch *directly* and the development branch merged in afterwards — then both copies sit in one range, and only the original gets flagged.
- **Relying on the `-x` trailer alone.** Picks made through the GitHub UI carry no trailer, so `ExtractCherryPickSources` (`internal/domain/commit/commit.entity.go`) returns nothing for them and no link exists to follow.
- **A test fixture that cherry-picks onto an unmoved branch.** Without `-x`, the copy shares its parent, tree, message, author, and timestamp with the original, so git hands back the *same commit object* — there is no duplicate to detect and the test fails for a reason that has nothing to do with the code under test. The branch has to move first (`setUpDuplicateInRange` in `internal/infrastructure/git/repository.adapter_internal_test.go`).
- **`git cherry` for the remaining gap.** It only compares the symmetric difference of two refs. When the range-start ref is an ancestor of `HEAD` — which it is, for `<ref>..HEAD` — the upstream-only side is empty and every commit comes back marked `+`.

## Solution

Two parts, both needed.

**1. Name the branch releases actually go out from, and make the resolved value visible.**

```bash
shipnotes <ref> --git.shipped_ref=origin/master   # or set git.shipped_ref in .shipnotes.yml
```

The resolver now reports what it settled on, and says when the value was inferred rather than given (the shipped-ref step in `internal/cli/resolver.service.go`):

```text
Reading already-released work from origin/develop (the repository's default branch; set git.shipped_ref to change it).
```

`console.Header()` moved up into `Run` (`internal/cli/cli.controller.go`) so this line and the pre-existing GitHub-inference warnings print *under* the banner instead of above it.

**2. Pair duplicate commits up inside the range.**

`markDuplicates` (`internal/infrastructure/git/repository.adapter.go`) flags commits that land the same change twice within `<ref>..HEAD`, on two kinds of evidence that fail in different places:

- an `-x` trailer naming another commit *in the same range* — an explicit link that survives a pick adapted around a merge conflict, where the content diverged;
- an identical `git patch-id --stable` (`patchIDs` in the same file) — content equality, the only signal left when the pick carried no trailer.

Both members of a pair are flagged, not one. Merge commits carry no patch of their own, so `git patch-id` emits no line for them and they can never pair with anything. A change that was reverted and then reapplied also shares a patch id with its first landing; `markDuplicates` leaves a patch-id group alone when an in-range `This reverts commit …` line names one of its members, because that is a revert history, not a copy.

## Why This Works

Each copy of the change is a commit of its own, and routing decides each commit separately. With the usual rule (`already_shipped: true` → `add_group: Already shipped`, `break`), a flagged copy stops there, but an unflagged copy falls through to the later rules and is listed as new work under its type's group. Its ticket then also reads as delivered in this release, and as `Outside Release` when the JQL does not return it. Flagging only the original therefore still shows the change as new.

In v0.x the cost was larger. Its gate was all-or-nothing per issue: the builder's `alreadyShippedKeys` retired a ticket only when *every* commit carrying it was flagged, so a ticket spanning a hotfix and a follow-up was not erased. One unflagged copy was enough to send the whole ticket back into `Extra`, so flagging only the original was indistinguishable from flagging nothing. Routing rules replaced that gate in 1.0.0; the need to flag every copy did not go away.

Both new signals are intra-range equivalence, so nothing outside the reported range has to be readable for them to work. Cause 1 needed no code change at all — only the right ref and a way to notice when it is wrong.

## Prevention

- **An inference that gates a feature must announce what it resolved.** The existing code warned only when *nothing* resolved. A wrong-but-valid guess was silent, and a fail-open feature has no other way to tell "no evidence" from "looking in the wrong place". Both `git.shipped_ref` and `github.repo` infer from git remotes when unset; the same trap applies to any future inference.
- **When already-shipped detection reports nothing, check the ref first, not the code.** `git symbolic-ref --short refs/remotes/origin/HEAD` against the branch releases really ship from is a two-second check that would have skipped this entire investigation. The `--format=json` output now answers it too: `run.shipped_ref` names the scanned ref and its `source` (`config`, `default_branch` or `none`), and each commit's `shipped_evidence` lists what flagged it, so an empty evidence list next to `source: default_branch` points straight at this failure.
- **In git fixtures, move the branch before cherry-picking.** A pick without `-x` onto an unmoved branch reproduces the original commit object byte-for-byte. `TestLogMarksDuplicatesInsideTheRange` (`internal/infrastructure/git/repository.adapter_internal_test.go`) covers both the `-x` and the trailer-less path against real `git`, and asserts the merge commit stays unflagged.
- **Detection stays fail-open.** `releasedSources` and `patchIDs` (`internal/infrastructure/git/repository.adapter.go`) both return nothing on any error, so a missing or unreadable ref never fails the run. That is deliberate — absent evidence is not evidence of a release — and it is exactly why the reporting line is load-bearing rather than cosmetic.
- **Known cost:** the patch-id pass reads the full diff of the range. Measured on a large downstream repository (not reproducible here) at 0.2s for a 32-commit release range and **17.5s** over full history. `Log` runs its three reads concurrently (`Repository.Log`), which does not help here — patch-id is the long pole, not a parallelizable tail.
- **Known gap:** a copy sitting *behind* the range start with no `-x` trailer is undetectable. Finding it would mean computing patch ids over the release ref's whole history.

## Related Issues

- `ARCHITECTURE.md` §9 carries both decision rows — reading the trailer from the release branch, and pairing duplicates inside the range — with the scope boundaries stated.
- Issue #34 records the shipped ref, where it came from (`run.shipped_ref`), and each commit's shipped evidence (`shipped_ref_trailer`, `x_trailer` or `patch_id`, with the other commit and where it sits) in the JSON output, so "looking in the wrong place" is visible in the notes themselves rather than only on stderr. A `cherry picked from commit` trailer that names a short hash still matches nothing; the missing evidence entry is now where that shows.
- The gate's original design (2026-08-13) left out two cases, and this work reopened both: patch-id equivalence for picks made without `-x`, and duplicates whose two copies both sit in the range. The second was left out because "it never occurs in the target workflow", and that assumption did not hold.
