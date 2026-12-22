use super::super::tests::TestRepository;
use super::*;
use crate::commit::short_hash;

/// Creates a repository whose `origin` has one commit and the pull requests 7 and 12. A second commit is not pushed.
fn with_pull_requests() -> (TestRepository, TestRepository) {
    let remote = TestRepository::bare();
    let repository = TestRepository::new();
    repository.git(&["remote", "add", "origin", &remote.path()]);
    repository.commit("a.txt", "a", "feat: a");
    let pull_requests = ["HEAD:refs/pull/7/head", "HEAD:refs/pull/12/head"];
    repository.git(&[&["push", "--quiet", "origin", "master"], &pull_requests[..]].concat());
    repository.commit("b.txt", "b", "feat: b");
    (repository, remote)
}

/// Opens the index as if `origin` was on GitHub.
fn index_with_origin(repository: &TestRepository) -> GithubIndex {
    GithubIndex {
        repository: repository.open(),
        remote: Some("origin"),
        url: "/no/such/repository".into(),
    }
}

#[tokio::test]
async fn the_index_uses_the_remote_that_points_at_the_repository() {
    let repository = TestRepository::new();
    repository.git(&["remote", "add", "origin", "https://github.com/acme/widgets.git"]);
    let index = GithubIndex::new(repository.open(), "https://github.com/acme/widgets").await;
    assert_eq!(index.remote, Some("origin"));
}

#[tokio::test]
async fn pull_requests_are_read_from_the_remote() {
    let (repository, _remote) = with_pull_requests();
    let numbers = index_with_origin(&repository).pull_requests().await.unwrap();
    assert_eq!(numbers, BTreeSet::from([7, 12]));
}

#[tokio::test]
async fn pull_requests_are_read_from_the_url_when_no_remote_points_there() {
    let (repository, remote) = with_pull_requests();
    let index = GithubIndex::new(repository.open(), &remote.path()).await;
    assert_eq!(index.pull_requests().await.unwrap(), BTreeSet::from([7, 12]));
}

#[tokio::test]
async fn a_repository_without_pull_requests_is_not_an_error() {
    let (repository, _remote) = TestRepository::with_releases();
    let numbers = index_with_origin(&repository).pull_requests().await.unwrap();
    assert_eq!(numbers, BTreeSet::new());
}

#[tokio::test]
async fn a_repository_that_cannot_be_read_is_an_error() {
    let repository = TestRepository::new();
    for url in ["/no/such/repository", "--upload-pack=evil", ""] {
        let index = GithubIndex::new(repository.open(), url).await;
        assert!(index.pull_requests().await.is_err(), "{url:?}");
    }
}

#[tokio::test]
async fn only_a_commit_on_a_fetched_branch_of_the_remote_is_found() {
    let (repository, _remote) = with_pull_requests();
    let pushed = repository.hash_of("HEAD~1");
    let not_pushed = repository.hash_of("HEAD");
    let short = short_hash(&pushed);
    let hashes = [short, &pushed, &not_pushed, "deadbeef", "master", "abc"];

    let found = index_with_origin(&repository).commits(&hashes).await;
    let expected = [short, &pushed].map(|hash| (hash.to_owned(), pushed.clone()));
    assert_eq!(found, BTreeMap::from(expected));
}

#[tokio::test]
async fn no_commit_is_found_without_a_remote() {
    let (repository, _remote) = with_pull_requests();
    let pushed = repository.hash_of("HEAD~1");
    let index = GithubIndex::new(repository.open(), "https://github.com/acme/other").await;
    assert_eq!(index.commits(&[&pushed]).await, BTreeMap::new());
}
