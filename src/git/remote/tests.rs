use super::super::tests::TestRepository;
use super::*;

/// Reads `url` into its host, organization, repository and whether it is SSH.
fn parts(url: &str) -> Option<(&str, &str, &str, bool)> {
    RemoteUrl::parse(url).map(|url| (url.host, url.org, url.repo, url.is_ssh))
}

#[test]
fn every_shape_of_a_remote_url_is_read() {
    for (url, host, org, is_ssh) in [
        ("https://github.com/acme/widgets.git", "github.com", "acme", false),
        ("https://github.com/acme/widgets", "github.com", "acme", false),
        ("https://github.com/acme/widgets/", "github.com", "acme", false),
        (
            "https://github.com/acme/widgets?tab=readme#top",
            "github.com",
            "acme",
            false,
        ),
        ("https://user@github.com/acme/widgets.git", "github.com", "acme", false),
        (
            "https://user:secret@github.com:443/acme/widgets.git",
            "github.com",
            "acme",
            false,
        ),
        ("https://github.com:/acme/widgets.git", "github.com", "acme", false),
        ("git://github.com/acme/widgets.git", "github.com", "acme", false),
        ("git@github.com:acme/widgets.git\n", "github.com", "acme", true),
        ("github.com:acme/widgets.git", "github.com", "acme", true),
        ("git@github-work:acme/widgets.git", "github-work", "acme", true),
        ("ssh://git@github.com/acme/widgets.git", "github.com", "acme", true),
        ("SSH://git@github.com:22/acme/widgets.git", "github.com", "acme", true),
        ("git@gitlab.com:group/sub/widgets.git", "gitlab.com", "group", true),
    ] {
        assert_eq!(parts(url), Some((host, org, "widgets", is_ssh)), "{url}");
    }
}

#[test]
fn a_url_without_a_host_and_a_repository_is_refused() {
    for url in [
        "",
        "not a remote",
        "/srv/git/widgets.git",
        "https://github.com",
        "https://github.com/acme",
        "https://github.com/acme/.git",
        "https:///acme/widgets",
        // The part after the host has to be a port. This is a mix with the `git@host:org/repo` form.
        "https://github.com:acme/group/widgets",
        "https://github.com:80:90/acme/widgets",
        "https://github.com:%zz/acme/widgets",
        "https://bad host/acme/widgets",
        // ssh would run the command in this option.
        "git@-oProxyCommand=evil:acme/widgets.git",
        "ssh://git@-oProxyCommand/acme/widgets.git",
    ] {
        assert_eq!(parts(url), None, "{url}");
    }
}

#[test]
fn a_repository_can_be_named_by_url_or_by_org_and_repo() {
    for spec in [
        "acme/widgets",
        "  acme/widgets  ",
        "acme/widgets.git",
        "https://github.com/acme/widgets",
        "https://github.com/acme/widgets.git",
        "git@github.com:acme/widgets.git",
        "ssh://git@github.com/acme/widgets.git",
    ] {
        let page = parse_github_spec(spec);
        assert_eq!(page.as_deref(), Some("https://github.com/acme/widgets"), "{spec}");
    }
    let other_host = parse_github_spec("https://gitlab.com/group/widgets");
    assert_eq!(other_host.as_deref(), Some("https://gitlab.com/group/widgets"));
    for spec in [
        "",
        "widgets",
        "acme/",
        "acme/widgets/extra",
        "not a repo",
        "https://github.com/acme",
    ] {
        assert_eq!(parse_github_spec(spec), None, "{spec}");
    }
}

#[tokio::test]
async fn the_web_page_comes_from_origin_and_then_from_upstream() {
    let repository = TestRepository::new();
    assert_eq!(repository.open().github_base_url().await, None);

    repository.git(&["remote", "add", "upstream", "https://github.com/acme/widgets.git"]);
    let page = repository.open().github_base_url().await;
    assert_eq!(page.as_deref(), Some("https://github.com/acme/widgets"));

    repository.git(&["remote", "add", "origin", "https://github.com/me/widgets.git"]);
    let page = repository.open().github_base_url().await;
    assert_eq!(page.as_deref(), Some("https://github.com/me/widgets"));

    repository.git(&["remote", "set-url", "origin", "/srv/git/widgets.git"]);
    assert_eq!(
        repository.open().github_base_url().await,
        None,
        "origin has no web page"
    );
}

#[tokio::test]
async fn an_ssh_alias_becomes_the_real_host() {
    for host in ["github-work", "github.com"] {
        let page = web_page(&format!("git@{host}:acme/widgets.git")).await;
        assert_eq!(page.as_deref(), Some("https://github.com/acme/widgets"), "{host}");
    }
    // Only SSH reads the aliases.
    let page = web_page("https://github-work/acme/widgets").await;
    assert_eq!(page.as_deref(), Some("https://github-work/acme/widgets"));
}

#[tokio::test]
async fn the_remote_of_a_web_page_is_found_in_any_letter_case() {
    let repository = TestRepository::new();
    repository.git(&["remote", "add", "origin", "https://github.com/me/widgets.git"]);
    repository.git(&["remote", "add", "upstream", "https://github.com/Acme/widgets.git"]);
    for (page, remote) in [
        ("https://github.com/me/widgets", Some("origin")),
        ("https://github.com/acme/widgets", Some("upstream")),
        ("https://github.com/acme/other", None),
    ] {
        assert_eq!(repository.open().remote_for(page).await, remote, "{page}");
    }
}
