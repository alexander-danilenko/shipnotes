//! Finds the web page of the repository, such as `https://github.com/acme/widgets`, from the URL of a git remote.

use super::{Repository, command};

/// The remotes that can name the GitHub repository, in the order they are tried.
const REMOTES: [&str; 2] = ["origin", "upstream"];

impl Repository {
    /// Returns the web page of the repository that `origin` names, or `upstream` when there is no `origin`.
    ///
    /// It returns `None` when there is no such remote, or when its URL has no organization and repository.
    pub async fn github_base_url(&self) -> Option<String> {
        for remote in REMOTES {
            if let Some(url) = self.remote_url(remote).await {
                return web_page(&url).await;
            }
        }
        None
    }

    /// Returns the remote that points at the web page `base_url`, if any.
    pub(super) async fn remote_for(&self, base_url: &str) -> Option<&'static str> {
        for remote in REMOTES {
            if let Some(url) = self.remote_url(remote).await
                && let Some(page) = web_page(&url).await
                && page.eq_ignore_ascii_case(base_url)
            {
                return Some(remote);
            }
        }
        None
    }

    /// Returns the URL that git fetches `remote` from.
    async fn remote_url(&self, remote: &str) -> Option<String> {
        self.git(&["remote", "get-url", remote]).await.ok()
    }
}

/// Returns the web page of the repository that a user names in `github.repo`: a URL, an SSH remote, or `org/repo`,
/// which is on github.com.
///
/// It returns `None` for anything else. An SSH host alias stays as it is.
#[must_use]
pub fn parse_github_spec(spec: &str) -> Option<String> {
    let spec = spec.trim();
    if spec.contains(':') {
        return RemoteUrl::parse(spec).map(|url| url.web_page(url.host));
    }
    let (org, repo) = org_and_repo(spec)?;
    // The user names one repository, so a third part is a mistake and not a page inside it.
    let is_exact = spec.trim_matches('/').split('/').count() == 2;
    is_exact.then(|| format!("https://github.com/{org}/{repo}"))
}

/// Returns the web page of the repository at the git remote `url`.
async fn web_page(url: &str) -> Option<String> {
    let url = RemoteUrl::parse(url)?;
    if url.is_ssh {
        Some(url.web_page(&real_host(url.host).await))
    } else {
        Some(url.web_page(url.host))
    }
}

/// Returns the real name of `host`, which can be an alias from `~/.ssh/config`. `ssh -G` prints the settings for a host
/// and does not connect to it.
async fn real_host(host: &str) -> String {
    let settings = command::output(command::ssh(&["-G", host])).await.unwrap_or_default();
    settings
        .lines()
        .find_map(|line| line.strip_prefix("hostname "))
        .unwrap_or(host)
        .to_owned()
}

/// The parts of a git remote URL.
#[derive(Debug, PartialEq, Eq)]
struct RemoteUrl<'a> {
    /// The host, or an SSH alias for it.
    host: &'a str,
    /// The first part of the path.
    org: &'a str,
    /// The last part of the path, without `.git`.
    repo: &'a str,
    /// Whether git connects with SSH, so that `host` can be an alias.
    is_ssh: bool,
}

impl<'a> RemoteUrl<'a> {
    /// Reads `https://host/org/repo.git`, the same with another scheme, or `git@host:org/repo.git`.
    fn parse(url: &'a str) -> Option<Self> {
        let url = url.trim();
        let (host, path, is_ssh) = if let Some((scheme, rest)) = url.split_once("://") {
            let (authority, path) = rest.split_once('/')?;
            let path = path.split_once(['?', '#']).map_or(path, |(path, _)| path);
            let host_and_port = after_user(authority);
            let (host, port) = host_and_port.split_once(':').unwrap_or((host_and_port, ""));
            if !port.bytes().all(|digit| digit.is_ascii_digit()) {
                return None;
            }
            (host, path, scheme.eq_ignore_ascii_case("ssh"))
        } else {
            let (host, path) = after_user(url).split_once(':')?;
            (host, path, true)
        };
        let (org, repo) = org_and_repo(path)?;
        is_host(host).then_some(Self {
            host,
            org,
            repo,
            is_ssh,
        })
    }

    /// Returns the page of this repository on `host`.
    fn web_page(&self, host: &str) -> String {
        format!("https://{host}/{}/{}", self.org, self.repo)
    }
}

/// Drops the `user@` in front of a host.
fn after_user(address: &str) -> &str {
    address.rsplit_once('@').map_or(address, |(_, host)| host)
}

/// Tells whether `host` can be a host name or an SSH alias. It cannot start with `-`, because `ssh` would read
/// `-oProxyCommand=...` as an option and run the command in it.
fn is_host(host: &str) -> bool {
    host.starts_with(|first: char| first.is_ascii_alphanumeric())
        && host.chars().all(|c| c.is_ascii_alphanumeric() || "._-".contains(c))
}

/// Returns the first and the last part of `path`, without a last `.git`. Hosts with nested groups have parts between.
fn org_and_repo(path: &str) -> Option<(&str, &str)> {
    let path = path.trim_matches('/');
    let (org, rest) = path.strip_suffix(".git").unwrap_or(path).split_once('/')?;
    let repo = rest.rsplit_once('/').map_or(rest, |(_, repo)| repo);
    (!repo.is_empty()).then_some((org, repo))
}

#[cfg(test)]
mod tests;
