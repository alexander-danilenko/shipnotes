//! The GitHub links of the notes, and the pull requests that a commit names.

use super::model::PullRequest;

/// Returns the page of a commit, or `""` when the repository is unknown.
pub(super) fn commit_url(repository_url: Option<&str>, hash: &str) -> String {
    repository_url.map_or_else(String::new, |base| format!("{base}/commit/{hash}"))
}

/// Returns the page of a pull request, or `""` when the repository is unknown.
pub(super) fn pull_request_url(repository_url: Option<&str>, number: u64) -> String {
    repository_url.map_or_else(String::new, |base| format!("{base}/pull/{number}"))
}

/// Lists the pull requests that `topic` names as `(#123)`, the form that GitHub writes into a squash merge. Each is
/// listed once.
pub(super) fn pull_requests(repository_url: Option<&str>, topic: &str) -> Vec<PullRequest> {
    let mut found: Vec<PullRequest> = Vec::new();
    for text in topic.split("(#").skip(1) {
        if let Some((digits, _)) = text.split_once(')')
            && digits.chars().all(|digit| digit.is_ascii_digit())
            && let Ok(number) = digits.parse()
            && found.iter().all(|earlier| earlier.number != number)
        {
            found.push(PullRequest {
                number,
                url: pull_request_url(repository_url, number),
            });
        }
    }
    found
}

#[cfg(test)]
mod tests;
