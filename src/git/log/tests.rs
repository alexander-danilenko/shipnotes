use std::fs;

use super::super::tests::{TestRepository, topics};
use super::*;
use crate::commit::{EvidenceMethod, ShippedEvidence};

/// Reads one commit by Jane Doe with `message`.
fn parse_message(message: &str) -> Commit {
    parse(&format!("{}\nJane Doe\n{message}", "a".repeat(40))).unwrap()
}

/// Makes the evidence that points at `hash`.
fn by(method: EvidenceMethod, hash: &str) -> ShippedEvidence {
    ShippedEvidence {
        method,
        hash: hash.into(),
    }
}

/// Makes the evidence that `hash` on `master` is a copy.
fn copied_to_master(hash: &str) -> ShippedEvidence {
    let shipped_ref = "master".into();
    by(EvidenceMethod::ShippedRefTrailer { shipped_ref }, hash)
}

/// Lists the evidence of each commit that has some, by hash.
fn evidence_in(commits: &[Commit]) -> BTreeMap<&str, &[ShippedEvidence]> {
    commits
        .iter()
        .filter(|commit| commit.is_already_shipped())
        .map(|commit| (commit.hash.as_str(), commit.shipped_evidence.as_slice()))
        .collect()
}

#[test]
fn a_record_becomes_a_commit() {
    let commit = parse_message("PROJ-1: Add login (#42)\n\nMore.\n\nCo-authored-by: Bob Smith <bob@example.com>\n");
    assert_eq!(commit.hash, "a".repeat(40));
    assert_eq!(commit.authors, ["Jane Doe", "Bob Smith"]);
    assert_eq!(commit.topic, "PROJ-1: Add login (#42)");
    assert_eq!(
        commit.message,
        "PROJ-1: Add login (#42)\n\nMore.\n\nCo-authored-by: Bob Smith <bob@example.com>"
    );
    assert_eq!(commit.shipped_evidence, []);
}

#[test]
fn an_empty_message_has_no_topic() {
    let commit = parse_message("\n");
    assert_eq!((commit.topic.as_str(), commit.message.as_str()), ("", ""));
}

#[test]
fn a_co_author_line_gives_a_name() {
    for (line, name) in [
        ("Co-authored-by: Bob Smith <bob@example.com>", Some("Bob Smith")),
        ("  co-AUTHORED-by:   Bob Smith  ", Some("Bob Smith")),
        ("Co-authored-by: Bob Smith <bob@example.com> and more", None),
        ("Co-authored-by: Bob Smith <>", None),
        ("Co-authored-by: Bob <a> <b>", None),
        ("Co-authored-by: <bob@example.com>", None),
        ("Co-authored-by:Bob Smith", None),
        ("Reviewed-by: Bob Smith <bob@example.com>", None),
    ] {
        let expected: Vec<&str> = ["Jane Doe"].into_iter().chain(name).collect();
        assert_eq!(parse_message(&format!("feat: a\n\n{line}")).authors, expected, "{line}");
    }
}

#[test]
fn an_author_is_listed_once() {
    let commit = parse_message("feat: a\n\nCo-authored-by: Jane Doe <jane@example.com>\nCo-authored-by: Bob");
    assert_eq!(commit.authors, ["Jane Doe", "Bob"]);
}

#[tokio::test]
async fn commits_after_the_start_are_listed_oldest_first() {
    let (repository, _remote) = TestRepository::with_releases();
    let commits = repository.open().log("v1.0.0", None).await.unwrap();
    assert_eq!(topics(&commits), ["feat: b", "feat: c"]);
    assert_eq!(commits[1].hash, repository.hash_of("HEAD"));
    assert_eq!(commits[1].authors, ["Test User"]);
}

#[tokio::test]
async fn an_author_without_an_email_is_listed() {
    let repository = TestRepository::new();
    let start = repository.commit("a.txt", "a", "feat: a");
    repository.git(&[
        "commit",
        "--quiet",
        "--allow-empty",
        "--author=Jane Doe <>",
        "-m",
        "feat: b",
    ]);
    assert_eq!(repository.git(&["log", "-1", "--format=%an <%ae>"]), "Jane Doe <>");
    let commits = repository.open().log(&start, None).await.unwrap();
    assert_eq!(commits[0].authors, ["Jane Doe"]);
}

#[tokio::test]
async fn a_range_without_commits_is_empty() {
    let (repository, _remote) = TestRepository::with_releases();
    assert_eq!(repository.open().log("HEAD", None).await.unwrap(), []);
}

#[tokio::test]
async fn a_start_that_does_not_exist_is_an_error_with_the_reason_of_git() {
    let (repository, _remote) = TestRepository::with_releases();
    let error = repository.open().log("no-such-tag", None).await.unwrap_err();
    let message = error.to_string();
    assert!(
        message.starts_with("git log failed: ") && message.contains("no-such-tag"),
        "{message}"
    );
}

#[tokio::test]
async fn a_message_that_looks_like_the_output_of_git_stays_one_commit() {
    let repository = TestRepository::new();
    repository.commit("a.txt", "a", "feat: a");
    let message = format!(
        "feat: b\n\ncommit {}\nAuthor: Eve <eve@example.com>\n---",
        "b".repeat(40)
    );
    repository.commit("b.txt", "b", &message);
    let commits = repository.open().log("HEAD~1", None).await.unwrap();
    assert_eq!(commits.len(), 1);
    assert_eq!(commits[0].message, message);
    assert_eq!(commits[0].authors, ["Test User"]);
}

/// Creates a fix and a feature on `develop`, and copies the fix to `master`, which releases it. `HEAD` is on `develop`,
/// so the range has the original, and only the copy on `master` has the trailer.
///
/// Returns the repository, the start of the range, the original and the copy.
fn with_copy_on_master() -> (TestRepository, String, String, String) {
    let repository = TestRepository::new();
    let start = repository.commit("base.txt", "base", "Base commit");
    repository.git(&["checkout", "--quiet", "-b", "develop"]);
    let original = repository.commit("fix.txt", "fix", "AB-1: urgent fix");
    repository.commit("feature.txt", "feature", "AB-2: new work");
    repository.git(&["checkout", "--quiet", "master"]);
    repository.git(&["cherry-pick", "-x", &original]);
    let copy = repository.hash_of("HEAD");
    repository.git(&["checkout", "--quiet", "develop"]);
    (repository, start, original, copy)
}

#[tokio::test]
async fn a_commit_that_the_shipped_ref_copied_is_already_shipped() {
    let (repository, start, original, copy) = with_copy_on_master();
    let commits = repository.open().log(&start, Some("master")).await.unwrap();
    assert_eq!(topics(&commits), ["AB-1: urgent fix", "AB-2: new work"]);
    assert_eq!(
        evidence_in(&commits),
        BTreeMap::from([(original.as_str(), &[copied_to_master(&copy)][..])])
    );
}

#[tokio::test]
async fn without_a_usable_shipped_ref_every_commit_is_new_work() {
    let (repository, start, ..) = with_copy_on_master();
    for shipped_ref in [None, Some("no-such-branch"), Some("--upload-pack=evil")] {
        let commits = repository.open().log(&start, shipped_ref).await.unwrap();
        assert_eq!(commits.len(), 2, "{shipped_ref:?}");
        assert_eq!(evidence_in(&commits), BTreeMap::new(), "{shipped_ref:?}");
    }
}

#[tokio::test]
async fn user_settings_and_files_do_not_change_what_is_read() {
    let (repository, start, original, copy) = with_copy_on_master();
    for (key, value) in [
        ("color.ui", "always"),
        ("color.diff", "always"),
        ("i18n.logOutputEncoding", "ISO-8859-1"),
        ("format.pretty", "oneline"),
    ] {
        repository.git(&["config", key, value]);
    }
    repository.commit("naïve.txt", "a", "fix: naïve");
    // Without a `--` after the ref, git asks whether this is the file or the branch.
    fs::write(repository.dir.path().join("master"), "").unwrap();

    let commits = repository.open().log(&start, Some("master")).await.unwrap();
    assert_eq!(topics(&commits), ["AB-1: urgent fix", "AB-2: new work", "fix: naïve"]);
    assert_eq!(
        evidence_in(&commits),
        BTreeMap::from([(original.as_str(), &[copied_to_master(&copy)][..])])
    );
}

#[tokio::test]
async fn both_copies_of_a_change_in_the_range_are_already_shipped() {
    for with_trailer in [true, false] {
        let repository = TestRepository::new();
        let start = repository.commit("base.txt", "base", "Base commit");
        repository.git(&["config", "color.diff", "always"]);
        repository.git(&["checkout", "--quiet", "-b", "develop"]);
        let original = repository.commit("fix.txt", "fix", "AB-1: urgent fix");
        repository.commit("feature.txt", "feature", "AB-2: new work");
        repository.git(&["checkout", "--quiet", "master"]);
        // The branch has to move first. Otherwise git makes the same commit again, and there is no copy.
        repository.commit("prep.txt", "prep", "AB-3: release prep");
        let options: &[&str] = if with_trailer { &["-x"] } else { &[] };
        repository.git(&[&["cherry-pick"], options, &[&original]].concat());
        let copy = repository.hash_of("HEAD");
        repository.git(&["merge", "--quiet", "--no-ff", "-m", "Merge develop", "develop"]);

        let commits = repository.open().log(&start, Some("master")).await.unwrap();
        assert_eq!(commits.len(), 5, "two copies, two other commits and the merge");
        let mut of_original = vec![by(EvidenceMethod::PatchId, &copy)];
        let mut of_copy = vec![by(EvidenceMethod::PatchId, &original)];
        if with_trailer {
            of_original.splice(0..0, [copied_to_master(&copy), by(EvidenceMethod::XTrailer, &copy)]);
            of_copy.insert(0, by(EvidenceMethod::XTrailer, &original));
        }
        let expected = BTreeMap::from([(original.as_str(), &of_original[..]), (copy.as_str(), &of_copy[..])]);
        assert_eq!(evidence_in(&commits), expected, "with a trailer: {with_trailer}");
    }
}

/// Commits a fix on `develop` and `nearby` on `master`, copies the fix to `master` without a trailer, and merges
/// `develop`. Asserts that both copies are found with each of the git `settings`.
async fn assert_copies_are_found(
    repository: &TestRepository,
    fix: impl FnOnce() -> String,
    nearby: impl FnOnce() -> String,
    settings: &[(&str, &str)],
) {
    let start = repository.hash_of("HEAD");
    repository.git(&["checkout", "--quiet", "-b", "develop"]);
    let original = fix();
    repository.git(&["checkout", "--quiet", "master"]);
    nearby();
    repository.git(&["cherry-pick", &original]);
    let copy = repository.hash_of("HEAD");
    repository.git(&["merge", "--quiet", "--no-ff", "-m", "Merge develop", "develop"]);

    for (key, value) in settings {
        repository.git(&["config", key, value]);
        let commits = repository.open().log(&start, None).await.unwrap();
        assert_eq!(
            evidence_in(&commits),
            BTreeMap::from([
                (original.as_str(), &[by(EvidenceMethod::PatchId, &copy)][..]),
                (copy.as_str(), &[by(EvidenceMethod::PatchId, &original)][..]),
            ]),
            "{key}={value}"
        );
        repository.git(&["config", "--unset", key]);
    }
}

/// With each setting, the patch of the fix has the line between its two parts, which only `master` changed.
#[tokio::test]
async fn a_larger_diff_context_of_the_user_does_not_hide_a_copy() {
    let repository = TestRepository::new();
    let same = "same\n".repeat(10);
    let lines = |fixed: &str, between: &str| format!("{fixed}\n{same}{between}\n{same}{fixed}\n");
    repository.commit("a.txt", lines("old", "old"), "Base commit");
    assert_copies_are_found(
        &repository,
        || repository.commit("a.txt", lines("new", "old"), "AB-1: urgent fix"),
        || repository.commit("a.txt", lines("old", "new"), "AB-2: nearby change"),
        &[("diff.context", "30"), ("diff.interHunkContext", "30")],
    )
    .await;
}

#[tokio::test]
async fn submodule_settings_of_the_user_do_not_hide_a_copy() {
    let repository = TestRepository::new();
    let update_submodule = |digit: &str, message: &str| {
        let entry = format!("160000,{},library", digit.repeat(40));
        repository.git(&["update-index", "--add", "--cacheinfo", &entry]);
        repository.git(&["commit", "--quiet", "-m", message]);
        repository.hash_of("HEAD")
    };
    update_submodule("1", "Base commit");
    assert_copies_are_found(
        &repository,
        || update_submodule("2", "AB-1: update the library"),
        || repository.commit("a.txt", "a", "AB-2: other change"),
        &[
            ("diff.submodule", "log"),
            ("diff.submodule", "diff"),
            ("diff.ignoreSubmodules", "all"),
        ],
    )
    .await;
}

/// With this setting, `git patch-id` miscounts the empty lines of the first part. It ends the patch in the second part,
/// and does not see `b.txt`.
#[tokio::test]
async fn changes_that_differ_only_after_empty_lines_are_not_copies() {
    let repository = TestRepository::new();
    let lines = |text: &str| format!("{text}\n\n\n{}{text}\n", "same\n".repeat(10));
    repository.git(&["config", "diff.suppressBlankEmpty", "true"]);
    let start = repository.commit("a.txt", lines("old"), "Base commit");
    for (branch, content) in [("develop", "one"), ("master", "two")] {
        repository.git(&["checkout", "--quiet", "-B", branch, &start]);
        fs::write(repository.dir.path().join("b.txt"), content).unwrap();
        repository.git(&["add", "b.txt"]);
        repository.commit("a.txt", lines("new"), content);
    }
    repository.git(&["merge", "--quiet", "-s", "ours", "-m", "Merge develop", "develop"]);

    let commits = repository.open().log(&start, None).await.unwrap();
    assert_eq!(commits.len(), 3);
    assert_eq!(evidence_in(&commits), BTreeMap::new());
}

#[tokio::test]
async fn a_reverted_and_reapplied_change_is_new_work() {
    let repository = TestRepository::new();
    let start = repository.commit("base.txt", "base", "Base commit");
    repository.commit("a.txt", "a", "feat: A");
    repository.git(&["revert", "--no-edit", "HEAD"]);
    repository.git(&["revert", "--no-edit", "HEAD"]);
    let commits = repository.open().log(&start, None).await.unwrap();
    assert_eq!(commits.len(), 3);
    assert_eq!(evidence_in(&commits), BTreeMap::new());
}
