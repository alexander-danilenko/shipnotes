//! The wait that Jira asks for when it gets too many requests. All requests of a client share it.
//!
//! See <https://developer.atlassian.com/cloud/jira/platform/rate-limiting/>.

use std::time::Duration;

use reqwest::StatusCode;
use tokio::sync::watch;
use tokio::time::{Instant, sleep_until};

/// How often one request is sent again. Atlassian recommends this number.
const MAX_RETRIES: u32 = 4;
/// The longest wait that the client accepts, so that a job in CI does not hang. The limit of requests for each second
/// ends sooner. The limit for each hour can need much more, and then a clear error is better.
const LONGEST: Duration = Duration::from_secs(60);

/// The current pause, if there is one.
#[derive(Debug, Clone)]
pub(super) struct Pause {
    /// When the last pause ends. Clones share the value.
    until: watch::Sender<Option<Instant>>,
    /// The shortest pause before the first retry. It doubles for each other one.
    first: Duration,
}

impl Pause {
    /// Prepares pauses of at least `first`.
    pub(super) fn new(first: Duration) -> Self {
        Self {
            until: watch::Sender::new(None),
            first,
        }
    }

    /// Waits until no pause is left. Another request can make the pause longer in the meantime.
    pub(super) async fn over(&self) {
        let mut waited = None;
        while let Some(until) = self.end()
            && waited != Some(until)
        {
            sleep_until(until).await;
            waited = Some(until);
        }
    }

    /// Starts a pause for all requests, after an answer to a request that was already sent again `retries` times.
    ///
    /// # Errors
    ///
    /// Returns why another try makes no sense.
    pub(super) fn start(&self, retry_after: Option<&str>, retries: u32) -> Result<(), String> {
        if retries >= MAX_RETRIES {
            return Err(format!("Jira still refuses the request after {MAX_RETRIES} more tries"));
        }
        let wait = wait(retry_after, self.first, retries);
        if wait > LONGEST {
            return Err(format!(
                "Jira asks for a wait of {} seconds, and shipnotes waits at most {}",
                wait.as_secs(),
                LONGEST.as_secs()
            ));
        }
        let until = Some(Instant::now() + wait);
        self.until.send_modify(|current| *current = until.max(*current));
        Ok(())
    }

    /// Waits for the first pause, and returns how long it still is. Without a pause it never ends.
    pub(super) async fn started(&self) -> Option<Duration> {
        let mut changes = self.until.subscribe();
        let until = *changes.wait_for(Option::is_some).await.ok()?;
        Some(until?.saturating_duration_since(Instant::now()))
    }

    /// Returns when the last pause ends.
    fn end(&self) -> Option<Instant> {
        *self.until.borrow()
    }
}

/// Tells whether Jira refused a request only for now. A server that is down also sends 503, but without a time.
pub(super) fn is_temporary(status: StatusCode, retry_after: Option<&str>) -> bool {
    status == StatusCode::TOO_MANY_REQUESTS || (status == StatusCode::SERVICE_UNAVAILABLE && retry_after.is_some())
}

/// Returns how long to wait before a retry: as long as Jira asks, but at least `first`, doubled for each earlier retry.
///
/// Jira documents only seconds. A date, which HTTP also allows, counts as no time.
fn wait(retry_after: Option<&str>, first: Duration, retries: u32) -> Duration {
    let asked = retry_after.and_then(|seconds| seconds.trim().parse().ok());
    let shortest = first.saturating_mul(2_u32.saturating_pow(retries));
    asked.map_or(shortest, |seconds| shortest.max(Duration::from_secs(seconds)))
}

#[cfg(test)]
mod tests;
