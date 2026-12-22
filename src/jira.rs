//! Loads tickets from the REST API of Jira. It only reads.

use std::collections::{BTreeMap, BTreeSet, VecDeque};
use std::env;
use std::pin::pin;
use std::time::Duration;

use reqwest::header::{ACCEPT, HeaderMap, HeaderName, LOCATION, RETRY_AFTER};
use reqwest::{NoProxy, Proxy, StatusCode, redirect};
use serde::de::DeserializeOwned;
use tokio::task::JoinSet;
use url::{Host, Url};

use crate::config::{Connection, JiraField, Secret};
use crate::issue::Issue;

mod error;
mod fields;
mod pause;
mod response;

pub use error::{Error, Failed};
use fields::Fields;
use pause::Pause;

/// How long one request can take, with its answer.
const TIMEOUT: Duration = Duration::from_secs(30);
/// The shortest wait before a refused request is sent again.
const FIRST_PAUSE: Duration = Duration::from_secs(1);
/// How many tickets one request asks for.
const PAGE_SIZE: usize = 50;
/// How many results one page of a search for keys can have. This is the most that Jira documents, and only for such a
/// search. Jira can return fewer, and the next page has the others.
const KEY_PAGE_SIZE: usize = 5000;
/// How many requests for tickets run at the same time. Jira Free allows 25 requests a second. If an answer takes about
/// 0.2 seconds (an assumption, not a measurement), more of them would mostly wait for the rate limit.
const MAX_CONCURRENT: usize = 5;
/// How many requests one answer can take when the site redirects.
const MAX_HOPS: usize = 10;
/// The endpoint that runs a JQL query.
const SEARCH_PATH: &str = "/rest/api/3/search/jql";
/// The endpoint that lists every field of the site.
const FIELD_LIST_PATH: &str = "/rest/api/3/field";
/// The Jira fields that an [`Issue`] is made of.
const ISSUE_FIELDS: &str = "summary,status,created,project";

/// What [`Client::load`] found.
#[derive(Debug)]
pub struct Loaded {
    /// The tickets, as far as Jira returned them. Each one has a text for every alias in `aliases`. Their order
    /// does not depend on which answer came first.
    pub issues: Vec<Issue>,
    /// The keys of all tickets that the query matches. `None` means that there was no query.
    pub filter_keys: Option<BTreeSet<String>>,
    /// The usable aliases of the configured fields, in the order of the config.
    pub aliases: Vec<String>,
    /// Why configured fields are blank or skipped, for a warning. Each problem is one line, with the alias and the
    /// place in the config.
    pub field_problems: Vec<String>,
}

/// A connection to one Jira site. Every method needs a `tokio` runtime with I/O and time.
#[derive(Debug, Clone)]
pub struct Client {
    /// Sends the requests.
    http: reqwest::Client,
    /// The site, without a user, a query or a fragment.
    site: Url,
    /// The email of the account.
    email: String,
    /// The API token of the account.
    token: Secret,
    /// The wait that Jira asked for. Clones share it.
    pause: Pause,
}

impl Client {
    /// Prepares the client. It sends nothing yet.
    ///
    /// # Errors
    ///
    /// Fails when the URL of the site or of the proxy is wrong, or when the system has no certificates to trust.
    pub fn new(connection: Connection<'_>) -> Result<Self, Error> {
        Self::with(connection, TIMEOUT, FIRST_PAUSE, |name| env::var(name).ok())
    }

    /// Returns the address of the site. It holds no password.
    #[must_use]
    pub fn site(&self) -> &Url {
        &self.site
    }

    /// Prepares a client with its own `timeout` and `first_pause`. `variable` reads the environment.
    fn with(
        connection: Connection<'_>,
        timeout: Duration,
        first_pause: Duration,
        variable: impl Fn(&str) -> Option<String>,
    ) -> Result<Self, Error> {
        let mut site =
            Url::parse(connection.base_url).map_err(|reason| Error::Setup(format!("jira.base_url: {reason}")))?;
        // The site is shown in messages, so it must not hold a password. Setting these fails only for a URL without a
        // host, which has none to remove.
        if site.set_username("").is_err() || site.set_password(None).is_err() {
            return Err(Error::Setup("jira.base_url: it has no host".to_owned()));
        }
        site.set_query(None);
        site.set_fragment(None);

        let mut builder = reqwest::Client::builder()
            .user_agent(concat!("shipnotes/", env!("CARGO_PKG_VERSION")))
            .timeout(timeout)
            .redirect(redirect::Policy::none()) // `send` follows them.
            .no_proxy(); // `proxies` reads the environment.
        let proxies = proxies(&site, variable)
            .map_err(|reason| Error::Setup(format!("the proxy variable: {}", error::chain(reason))))?;
        for proxy in proxies {
            builder = builder.proxy(proxy);
        }
        Ok(Self {
            http: builder.build().map_err(|reason| Error::Setup(error::chain(reason)))?,
            site,
            email: connection.email.to_owned(),
            token: connection.token.clone(),
            pause: Pause::new(first_pause),
        })
    }

    /// Waits until Jira limits the requests for the first time, and returns for how long they stop. Without a limit it
    /// never ends, so run it beside [`Client::load`].
    pub async fn paused(&self) -> Option<Duration> {
        self.pause.started().await
    }

    /// Loads the tickets with these `keys` and the tickets that the query `jql` matches, as far as Jira returns them,
    /// with the configured `fields`.
    ///
    /// Jira leaves out a ticket that the account cannot see. It returns a moved ticket under its new key. So a wrong
    /// account can look like an empty result.
    ///
    /// Call it once for a run. Without keys and a query it sends nothing, but it still checks the aliases.
    ///
    /// # Errors
    ///
    /// Fails when a request for tickets fails, for example because the query is wrong. Jira can reject a whole request
    /// because of one key. A problem with a configured field is never an error, but [`Failed`] has those found so far.
    pub async fn load(
        &self,
        keys: &BTreeSet<String>,
        fields: &[JiraField],
        jql: Option<&str>,
    ) -> Result<Loaded, Failed> {
        let mut fields = Fields::new(fields);
        let loaded = self.load_with(keys, &mut fields, jql).await;
        let (aliases, field_problems) = fields.into_parts();
        match loaded {
            Ok((issues, filter_keys)) => Ok(Loaded {
                issues,
                filter_keys,
                aliases,
                field_problems,
            }),
            Err(error) => Err(Failed { error, field_problems }),
        }
    }

    /// Does the work of [`Client::load`], and returns the tickets and the keys that the query matches.
    async fn load_with(
        &self,
        keys: &BTreeSet<String>,
        fields: &mut Fields<'_>,
        jql: Option<&str>,
    ) -> Result<(Vec<Issue>, Option<BTreeSet<String>>), Error> {
        let mut asked_fields = fields.is_empty().then(|| fields.search_list(ISSUE_FIELDS));
        let mut filter_keys = None;
        let mut waiting: VecDeque<_> = batches(keys).into();
        let mut running = JoinSet::new();
        let mut started = 0_usize;
        let mut found = BTreeMap::new();

        // Nothing here waits for something that it does not need. The list of fields goes first only for the tickets.
        let mut field_list = pin!(self.get(FIELD_LIST_PATH, &[], "All Jira fields requested"));
        let mut filter = pin!(self.search_keys(jql.unwrap_or_default()));
        loop {
            while let Some(asked_fields) = &asked_fields
                && running.len() < MAX_CONCURRENT
                && let Some((query, asked)) = waiting.pop_front()
            {
                let (client, asked_fields, number) = (self.clone(), asked_fields.clone(), started);
                started += 1;
                running.spawn(async move {
                    let issues = client.search(&query, &asked_fields, PAGE_SIZE, &asked).await;
                    issues.map(|issues| (number, issues))
                });
            }
            tokio::select! {
                listed = &mut field_list, if asked_fields.is_none() && !waiting.is_empty() => {
                    fields.resolve(listed);
                    asked_fields = Some(fields.search_list(ISSUE_FIELDS));
                }
                matched = &mut filter, if jql.is_some() && filter_keys.is_none() => {
                    let matched = matched?;
                    waiting.extend(batches(&(&matched - keys)));
                    filter_keys = Some(matched);
                }
                Some(batch) = running.join_next() => {
                    let (number, issues) = batch??;
                    found.insert(number, issues);
                }
                else => break,
            }
        }

        let issues = found
            .into_values()
            .flatten()
            .map(|issue| {
                let values = fields.read(&issue);
                issue.into_domain(values)
            })
            .collect();
        Ok((issues, filter_keys))
    }

    /// Returns the keys of all tickets that the query of the user matches. A blank query matches nothing.
    async fn search_keys(&self, jql: &str) -> Result<BTreeSet<String>, Error> {
        if jql.trim().is_empty() {
            return Ok(BTreeSet::new());
        }
        let found = self
            .search(jql, "key", KEY_PAGE_SIZE, &format!("JQL query: {jql}"))
            .await?;
        Ok(found.into_iter().map(|issue| issue.key).collect())
    }

    /// Runs a query and reads all its pages. `fields` lists the Jira fields to return, and `asked` describes the
    /// request in an error.
    async fn search(
        &self,
        jql: &str,
        fields: &str,
        page_size: usize,
        asked: &str,
    ) -> Result<Vec<response::Issue>, Error> {
        let page_size = page_size.to_string();
        let mut found = Vec::new();
        let mut page_token = String::new();
        loop {
            let mut query = vec![("jql", jql), ("maxResults", &page_size), ("fields", fields)];
            if !page_token.is_empty() {
                query.push(("nextPageToken", &page_token));
            }
            let page: response::Page = self.get(SEARCH_PATH, &query, asked).await?;
            let issues = page.issues.unwrap_or_default();
            let is_empty = issues.is_empty();
            found.extend(issues);
            match page.next_page_token {
                Some(next) if !next.is_empty() && !is_empty => page_token = next,
                _ => return Ok(found),
            }
        }
    }

    /// Reads the JSON at `path` of the site. When Jira refuses the request only for now, it waits and tries again.
    async fn get<T: DeserializeOwned>(&self, path: &str, query: &[(&str, &str)], asked: &str) -> Result<T, Error> {
        let mut url = self.site.clone();
        url.set_path(&format!("{}{path}", self.site.path().trim_end_matches('/')));
        let shown = url.to_string();
        url.query_pairs_mut().extend_pairs(query);
        let mut retries = 0;
        loop {
            self.pause.over().await;
            let (status, headers, body) = self.send(url.clone(), &shown).await?;
            if status.is_success() {
                return serde_json::from_slice(&body).map_err(|reason| Error::unexpected(shown, &reason, &body));
            }
            let refusal = Error::rejected(status, shown.clone(), asked, &body);
            let retry_after = text_of(&headers, RETRY_AFTER);
            if !pause::is_temporary(status, retry_after) {
                return Err(refusal);
            }
            if let Err(why) = self.pause.start(retry_after, retries) {
                return Err(Error::Limited {
                    why,
                    refusal: Box::new(refusal),
                });
            }
            retries += 1;
        }
    }

    /// Sends one request and returns the answer. `shown` is the URL for an error.
    ///
    /// It follows redirects itself, because reqwest drops the token on the way from `http` to `https`, and goes on to
    /// other sites without it, where only a login page can answer.
    async fn send(&self, mut url: Url, shown: &str) -> Result<(StatusCode, HeaderMap, Vec<u8>), Error> {
        for _ in 0..MAX_HOPS {
            let response = self
                .http
                .get(url.clone())
                .basic_auth(&self.email, Some(self.token.expose()))
                .header(ACCEPT, "application/json")
                .send()
                .await
                .map_err(|reason| Error::unreachable(&self.site, reason))?;
            let status = response.status();
            let headers = response.headers().clone();
            if status.is_redirection()
                && let Some(target) = text_of(&headers, LOCATION).and_then(|location| url.join(location).ok())
            {
                if !may_have_token(&self.site, &target) {
                    return Err(Error::redirected(&self.site, &target));
                }
                url = target;
                continue;
            }
            let body = response
                .bytes()
                .await
                .map_err(|reason| Error::unreachable(&self.site, reason))?;
            return Ok((status, headers, body.into()));
        }
        Err(Error::RedirectLoop { url: shown.to_owned() })
    }
}

/// Reads a header that is text.
fn text_of(headers: &HeaderMap, name: HeaderName) -> Option<&str> {
    headers.get(name)?.to_str().ok()
}

/// Returns the proxies that the environment names for requests to `site`. A site on this machine has none, as in
/// version 1: a proxy cannot reach it, and must not see its token.
///
/// There is one for each scheme, because the site can redirect from `http` to `https`.
fn proxies(site: &Url, variable: impl Fn(&str) -> Option<String>) -> reqwest::Result<Vec<Proxy>> {
    let is_this_machine = match site.host() {
        Some(Host::Domain(name)) => name == "localhost",
        Some(Host::Ipv4(ip)) => ip.is_loopback(),
        Some(Host::Ipv6(ip)) => ip.is_loopback(),
        None => false,
    };
    let mut proxies = Vec::new();
    if is_this_machine {
        return Ok(proxies);
    }
    if let Some(proxy) = proxy_for("http", &variable) {
        proxies.push(Proxy::http(proxy)?);
    }
    if let Some(proxy) = proxy_for("https", &variable) {
        proxies.push(Proxy::https(proxy)?);
    }
    let direct = NoProxy::from_string(&no_proxy_list(variable));
    Ok(proxies
        .into_iter()
        .map(|proxy| proxy.no_proxy(direct.clone()))
        .collect())
}

/// Returns the proxy that the environment names for the URLs of a `scheme`.
///
/// With `socks5`, reqwest looks up the host name on this machine. Maybe only the proxy knows an internal host, so it
/// must get the name, as in version 1. That is what `socks5h` means.
fn proxy_for(scheme: &str, variable: impl Fn(&str) -> Option<String>) -> Option<String> {
    let proxy = first_set(&format!("{scheme}_proxy"), variable)?;
    Some(match proxy.strip_prefix("socks5://") {
        Some(address) => format!("socks5h://{address}"),
        None => proxy,
    })
}

/// Returns the hosts that need no proxy. reqwest does not know the form `*.example.com`, but takes `.example.com`.
fn no_proxy_list(variable: impl Fn(&str) -> Option<String>) -> String {
    first_set("no_proxy", variable).unwrap_or_default().replace("*.", ".")
}

/// Reads a variable by its upper case name, or by its lower case `name` when that one is not set or empty.
fn first_set(name: &str, variable: impl Fn(&str) -> Option<String>) -> Option<String> {
    [name.to_uppercase().as_str(), name]
        .into_iter()
        .filter_map(variable)
        .find(|value| !value.is_empty())
}

/// Tells whether a redirect can get the token: only on the same site, or on its `https` version.
fn may_have_token(site: &Url, target: &Url) -> bool {
    let is_upgrade = site.scheme() == "http" && target.scheme() == "https" && site.host() == target.host();
    site.origin() == target.origin() || is_upgrade
}

/// Splits `keys` into requests. Each one has its query and its description for an error.
fn batches(keys: &BTreeSet<String>) -> Vec<(String, String)> {
    let keys: Vec<&str> = keys.iter().map(String::as_str).collect();
    keys.chunks(PAGE_SIZE)
        .map(|batch| (keys_query(batch), describe_keys(batch)))
        .collect()
}

/// Writes the query that finds tickets by key. A quote in a key cannot end its text and change the query.
fn keys_query(keys: &[&str]) -> String {
    let quoted: Vec<String> = keys
        .iter()
        .map(|key| format!("\"{}\"", key.replace('\\', r"\\").replace('"', "\\\"")))
        .collect();
    format!("key IN ({})", quoted.join(","))
}

/// Names the first keys of a request, and counts the others.
fn describe_keys(keys: &[&str]) -> String {
    let (shown, others) = keys.split_at(keys.len().min(5));
    let more = match others.len() {
        0 => String::new(),
        count => format!(" (and {count} more)"),
    };
    format!("Issue keys requested: {}{more}", shown.join(", "))
}

#[cfg(test)]
mod tests;
