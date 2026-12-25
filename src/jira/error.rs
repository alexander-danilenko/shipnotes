//! What to tell the user when Jira gives no tickets.

use std::error::Error as StdError;
use std::iter;

use reqwest::StatusCode;
use tokio::task::JoinError;
use url::Url;

use super::response;

/// How much of an answer that is not from Jira a message shows, in characters.
const EXCERPT_LENGTH: usize = 200;

/// Why [`Client::load`](super::Client::load) failed, and what it found out before that.
#[derive(Debug, thiserror::Error)]
#[error("{error}")]
pub struct Failed {
    /// Why Jira gave no tickets.
    pub error: Error,
    /// The same as [`Loaded::field_problems`](super::Loaded::field_problems), as far as they are known.
    pub field_problems: Vec<String>,
}

/// Why Jira gave no tickets. No message holds the API token.
#[derive(Debug, thiserror::Error)]
pub enum Error {
    /// The client could not be made.
    #[error(
        "could not prepare the connection to Jira: {0}\n\nCheck jira.base_url and the HTTPS_PROXY variable. On Linux, \
         also install the CA certificates of the system (the package ca-certificates), or set SSL_CERT_FILE."
    )]
    Setup(String),
    /// No complete answer came back.
    #[error(
        "Failed to connect to Jira API at {site}

Error: {reason}

Possible causes:
  • Network connectivity issues
  • Corporate firewall or proxy blocking the request
  • A TLS certificate that this system does not trust
  • Cloudflare Warp VPN may be interfering with network requests

Troubleshooting steps:
  1. Check your internet connection
  2. Verify Jira URL is accessible: {site}
  3. If using Cloudflare Warp VPN, try disabling it temporarily
  4. Check if corporate firewall/proxy requires configuration
  5. Verify DNS resolution for: {host}"
    )]
    Unreachable {
        /// The Jira site.
        site: String,
        /// The host name of the site.
        host: String,
        /// The error and its causes.
        reason: String,
    },
    /// Jira answered with an error status.
    #[error(
        "Jira API request failed with status {status}\n\nRequest URL: {url}\n{asked}\n\n{details}\n\n{}",
        guidance(*status)
    )]
    Rejected {
        /// The HTTP status.
        status: StatusCode,
        /// The URL of the request, without its query.
        url: String,
        /// The keys or the query of the request.
        asked: String,
        /// What Jira says about it.
        details: String,
    },
    /// Jira limits the requests, and waiting did not help or would take too long.
    #[error("{why}.\n\n{refusal}")]
    Limited {
        /// Why the client gave up.
        why: String,
        /// The last answer.
        refusal: Box<Self>,
    },
    /// The answer is not what the Jira API sends.
    #[error(
        "{url} did not answer as the Jira API does ({reason}).\n\n{details}\n\nCheck that jira.base_url is the address \
         of your Jira site, and that no login page or proxy answers in its place."
    )]
    Unexpected {
        /// The URL of the request, without its query.
        url: String,
        /// Why the answer could not be read.
        reason: String,
        /// The start of the answer, or what it is.
        details: String,
    },
    /// The site sends the request to another site.
    #[error(
        "{site} redirects the request to {target}. shipnotes does not follow, because it sends the API token only to \
         the site in jira.base_url.\n\nIf Jira moved, set jira.base_url to its new address. If {target} is a login \
         page, use an address of Jira that accepts API tokens."
    )]
    Redirected {
        /// The Jira site.
        site: String,
        /// The scheme, host and port of the other site.
        target: String,
    },
    /// The redirects of the site do not end.
    #[error("{url} redirects too many times. Check that jira.base_url is the address of your Jira site.")]
    RedirectLoop {
        /// The URL of the request, without its query.
        url: String,
    },
    /// A request panicked.
    #[error("a request to Jira crashed: this is a bug in shipnotes")]
    Crashed(#[from] JoinError),
}

impl Error {
    /// Explains a request to `site` that got no complete answer.
    pub(super) fn unreachable(site: &Url, reason: reqwest::Error) -> Self {
        Self::Unreachable {
            site: site.to_string(),
            host: site.host_str().unwrap_or_default().to_owned(),
            reason: chain(reason),
        }
    }

    /// Explains the redirect from `site` to `target`. The path and the query of `target` can hold a session.
    pub(super) fn redirected(site: &Url, target: &Url) -> Self {
        Self::Redirected {
            site: site.to_string(),
            target: target.origin().ascii_serialization(),
        }
    }

    /// Explains an answer with an error status.
    pub(super) fn rejected(status: StatusCode, url: String, asked: &str, body: &[u8]) -> Self {
        let reasons = response::reasons(body);
        let details = if reasons.is_empty() {
            excerpt(body)
        } else {
            format!("Jira reported:\n  • {}", reasons.join("\n  • "))
        };
        Self::Rejected {
            status,
            url,
            asked: asked.to_owned(),
            details,
        }
    }

    /// Explains an answer that could not be read.
    pub(super) fn unexpected(url: String, reason: &serde_json::Error, body: &[u8]) -> Self {
        Self::Unexpected {
            url,
            // It can quote a whole text of the answer.
            reason: cut(&reason.to_string()),
            details: excerpt(body),
        }
    }
}

/// Writes an error of reqwest and its causes in one line. Its URL is left out, because it holds the whole query.
pub(super) fn chain(error: reqwest::Error) -> String {
    let error = error.without_url();
    let causes: Vec<String> = iter::successors(Some(&error as &dyn StdError), |&error| error.source())
        .map(ToString::to_string)
        .collect();
    causes.join(": ")
}

/// Describes a `body` without the reasons of Jira. A web page is only named, because its text helps nobody.
fn excerpt(body: &[u8]) -> String {
    let text = String::from_utf8_lossy(body);
    let text = text.split_whitespace().collect::<Vec<_>>().join(" ");
    if text.is_empty() {
        return "The response is empty.".to_owned();
    }
    if text.starts_with('<') {
        return "The response is a web page, not JSON.".to_owned();
    }
    format!("Response details:\n{}", cut(&text))
}

/// Shortens a long `text`.
fn cut(text: &str) -> String {
    let start: String = text.chars().take(EXCERPT_LENGTH).collect();
    let more = if start.len() < text.len() { "..." } else { "" };
    format!("{start}{more}")
}

/// Returns the likely causes of an error status, and what to do.
fn guidance(status: StatusCode) -> &'static str {
    match status {
        StatusCode::BAD_REQUEST => {
            "Possible causes:
  • The JQL query has a syntax error
  • It references a field, function, or value Jira does not recognize
  • A project or issue key in the query does not exist

Troubleshooting steps:
  1. Review the JQL query shown above
  2. Test the query in Jira's issue search (Filters → Advanced search) to see the exact error
  3. Check that field names and values are spelled correctly"
        }
        StatusCode::UNAUTHORIZED => {
            "Possible causes:
  • Invalid JIRA credentials (email or API token)
  • The API token has expired or been revoked

Troubleshooting steps:
  1. Verify SHIPNOTES_JIRA_EMAIL and SHIPNOTES_JIRA_TOKEN environment variables
  2. Check if your API token has expired and create a new one if needed"
        }
        StatusCode::FORBIDDEN => {
            "Possible causes:
  • Your account lacks permission to access the requested issues or projects
  • The account is not a member of the required Jira project

Troubleshooting steps:
  1. Verify you can open the requested issues/projects in Jira directly
  2. Ask a Jira administrator to grant the necessary project permissions"
        }
        StatusCode::NOT_FOUND => {
            "Possible causes:
  • The Jira base URL is incorrect
  • The Jira REST API endpoint has changed or is unavailable

Troubleshooting steps:
  1. Verify SHIPNOTES_JIRA_BASE_URL points to your Jira site (e.g. https://your-org.atlassian.net)
  2. Confirm the site is reachable in a browser"
        }
        StatusCode::TOO_MANY_REQUESTS => {
            "Possible causes:
  • Too many requests sent to Jira in a short period (rate limited)

Troubleshooting steps:
  1. Wait a short while before retrying
  2. Reduce how frequently you run the tool"
        }
        _ => {
            "Possible causes:
  • Invalid JIRA credentials (email or API token)
  • Insufficient permissions to access the requested issues
  • JIRA API endpoint changed or unavailable
  • Rate limiting - too many requests

Troubleshooting steps:
  1. Verify SHIPNOTES_JIRA_EMAIL and SHIPNOTES_JIRA_TOKEN environment variables
  2. Check if your API token has expired
  3. Verify you have access to the requested issues in JIRA
  4. Check JIRA status page for service outages"
        }
    }
}
