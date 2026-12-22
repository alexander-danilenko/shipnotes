use super::super::tests::{TestRepository, topics};
use super::*;

/// Names that git would read as an option.
const OPTIONS: [&str; 4] = ["-", "-b", "--upload-pack=evil", "--output=foo"];

#[test]
fn a_ref_name_is_one_that_git_accepts() {
    for name in [
        "master",
        "origin/main",
        "release/2.1",
        "v1.0.0",
        "a",
        "v1.2.3-rc.1",
        "feature/a.b",
        "a_b",
    ] {
        assert!(is_ref_name(name), "{name:?} is valid");
    }
    for name in [
        "",
        "origin/main; rm -rf /",
        "with space",
        "/leading",
        "bad..ref",
        "release//2.1",
        "release/.hidden",
        "trailing/",
        "trailing.",
        "main.lock",
        "release.lock/2.1",
    ]
    .into_iter()
    .chain(OPTIONS)
    {
        assert!(!is_ref_name(name), "{name:?} is not valid");
    }
}

#[test]
fn a_range_starts_at_head_a_hash_or_a_ref_name() {
    let full = "0123456789abcdef0123456789abcdef01234567";
    let ancestor = format!("{full}~12");
    for reference in [
        "HEAD",
        "HEAD~1",
        "HEAD~25",
        "abc1234",
        "ABCDEF0",
        "abc1234~3",
        "v1.1.0",
        full,
        &ancestor,
    ] {
        assert!(is_range_start(reference), "{reference:?} is valid");
    }
    let too_long = format!("{full}8~1");
    for reference in [
        "",
        "   ",
        "HEAD~",
        "HEAD ",
        "HEAD~x",
        "HEAD~1~2",
        "abc12~1",
        "xyz1234~1",
        "abc1234;rm -rf",
        "v1..v2",
        &too_long,
    ]
    .into_iter()
    .chain(OPTIONS)
    {
        assert!(!is_range_start(reference), "{reference:?} is not valid");
    }
}

#[tokio::test]
async fn a_ref_resolves_to_its_commit() {
    let (repository, _remote) = TestRepository::with_releases();
    let release = repository.hash_of("v1.1.0^{commit}");
    let tag_object = repository.hash_of("v1.1.0");
    assert_ne!(tag_object, release, "v1.1.0 is an annotated tag");
    let head = repository.hash_of("HEAD");

    for (reference, expected) in [
        ("v1.1.0", Some(&release)),
        (&tag_object, Some(&release)),
        ("HEAD~1", Some(&release)),
        ("HEAD", Some(&head)),
        ("no-such-tag", None),
        ("HEAD~50", None),
        ("0123456789abcdef0123456789abcdef01234567", None),
    ] {
        let resolved = repository.open().resolve_commit(reference).await.unwrap();
        assert_eq!(resolved.as_ref(), expected, "{reference}");
    }
}

#[tokio::test]
async fn a_ref_that_looks_like_an_option_is_refused() {
    let repository = TestRepository::new();
    repository.commit("a.txt", "a", "feat: a");
    for option in OPTIONS {
        let resolved = repository.open().resolve_commit(option).await;
        assert!(matches!(resolved, Err(Error::InvalidRangeStart(name)) if name == option));
        let log = repository.open().log(option, None).await;
        assert!(matches!(log, Err(Error::InvalidRangeStart(name)) if name == option));
        let tag = repository.open().newest_reachable_tag(Some(option)).await;
        assert!(matches!(tag, Err(Error::InvalidRemote)), "{option}");
    }
}

/// The error goes to stderr and to CI logs.
#[tokio::test]
async fn a_url_in_place_of_a_remote_name_is_refused_without_showing_its_password() {
    let url = "https://user:secret@github.com/acme/widgets";
    let error = TestRepository::new()
        .open()
        .newest_reachable_tag(Some(url))
        .await
        .unwrap_err();
    let shown = format!("{error} {error:?}");
    assert!(shown.contains("git.remote") && !shown.contains("secret"), "{shown}");
}

#[tokio::test]
async fn a_folder_outside_a_repository_is_an_error_and_not_a_missing_commit() {
    let dir = tempfile::tempdir().unwrap();
    let error = Repository::new(dir.path()).resolve_commit("HEAD").await.unwrap_err();
    assert!(error.to_string().contains("not a git repository"), "{error}");
}

#[tokio::test]
async fn the_default_branch_is_the_one_that_git_clone_recorded() {
    let (repository, remote) = TestRepository::with_releases();
    assert_eq!(repository.open().default_branch().await, None);

    remote.git(&["symbolic-ref", "HEAD", "refs/heads/master"]);
    let clone = TestRepository::bare();
    clone.git(&["clone", "--quiet", &remote.path(), "clone"]);
    let cloned = Repository::new(clone.dir.path().join("clone"));
    assert_eq!(cloned.default_branch().await.as_deref(), Some("origin/master"));
}

#[tokio::test]
async fn the_range_starts_at_the_newest_tag_that_head_contains() {
    let (repository, _remote) = TestRepository::with_releases();
    // This release is on a branch that master never merged.
    repository.git(&["checkout", "--quiet", "-b", "sibling", "v1.0.0"]);
    repository.commit("s.txt", "s", "feat: sibling");
    repository.git(&["tag", "v2.0.0"]);
    repository.git(&["push", "--quiet", "origin", "v2.0.0"]);
    repository.git(&["checkout", "--quiet", "master"]);
    let expected = Tag {
        name: "v1.1.0".into(),
        hash: repository.hash_of("v1.1.0"),
    };
    // The hash is enough: the tag does not have to exist here.
    repository.git(&["tag", "--delete", "v1.1.0"]);

    for remote in [None, Some("origin")] {
        let tag = repository.open().newest_reachable_tag(remote).await.unwrap();
        assert_eq!(tag, expected, "remote {remote:?}");
    }
    let commits = repository.open().log(&expected.hash, None).await.unwrap();
    assert_eq!(topics(&commits), ["feat: c"]);
}

#[tokio::test]
async fn without_a_remote_or_a_tag_the_range_has_no_default_start() {
    let repository = TestRepository::new();
    repository.commit("a.txt", "a", "feat: a");
    let tag = repository.open().newest_reachable_tag(None).await;
    assert!(matches!(tag, Err(Error::NoReleaseTag)), "no remote: {tag:?}");

    let remote = TestRepository::bare();
    repository.git(&["remote", "add", "origin", &remote.path()]);
    repository.git(&["push", "--quiet", "origin", "master"]);
    let tag = repository.open().newest_reachable_tag(None).await;
    assert!(matches!(tag, Err(Error::NoReleaseTag)), "no tag: {tag:?}");
}

#[tokio::test]
async fn an_unknown_remote_is_an_error_with_the_reason_of_git() {
    let repository = TestRepository::new();
    let error = repository.open().newest_reachable_tag(Some("nope")).await.unwrap_err();
    let message = error.to_string();
    assert!(
        message.starts_with("git ls-remote failed: ") && message.contains("nope"),
        "{message}"
    );
}
