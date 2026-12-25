use std::io::{Read as _, Write as _};
use std::net::TcpListener;
use std::sync::mpsc;
use std::thread;

use reqwest::StatusCode;
use serde_json::{Value, json};
use wiremock::matchers::{
    any, basic_auth, header, method, path, query_param, query_param_contains, query_param_is_missing,
};
use wiremock::{Mock, MockServer, ResponseTemplate};

use super::*;
use crate::issue::Timestamp;

const TOKEN: &str = "s3cret-token";
const EMAIL: &str = "ci@example.com";
/// The credentials as the `Authorization` header holds them.
const ENCODED: &str = "Y2lAZXhhbXBsZS5jb206czNjcmV0LXRva2Vu";

fn client_with(base_url: &str, timeout: Duration, variables: &[(&str, &str)]) -> Result<Client, Error> {
    let connection = Connection {
        base_url,
        email: EMAIL,
        token: &Secret::new(TOKEN),
    };
    Client::with(connection, timeout, Duration::from_millis(1), environment(variables))
}

/// Reads `variables` as if they were the environment.
fn environment(variables: &[(&str, &str)]) -> impl Fn(&str) -> Option<String> {
    |name| {
        let (_, value) = variables.iter().find(|(key, _)| *key == name)?;
        Some((*value).to_owned())
    }
}

pub(super) fn client(base_url: &str) -> Client {
    client_with(base_url, TIMEOUT, &[]).unwrap()
}

pub(super) fn keys(keys: &[&str]) -> BTreeSet<String> {
    keys.iter().map(|key| (*key).to_owned()).collect()
}

/// Starts a Jira that gives `answer` to every request.
async fn jira(answer: ResponseTemplate) -> MockServer {
    let server = MockServer::start().await;
    Mock::given(any()).respond_with(answer).mount(&server).await;
    server
}

pub(super) fn json_answer(body: Value) -> ResponseTemplate {
    ResponseTemplate::new(200).set_body_json(body)
}

/// Starts a Jira whose results have two pages: `PROJ-1` and `PROJ-2`, then `PROJ-3`.
async fn paged_jira() -> MockServer {
    let server = MockServer::start().await;
    Mock::given(query_param_is_missing("nextPageToken"))
        .respond_with(json_answer(
            json!({"issues": [{"key": "PROJ-1"}, {"key": "PROJ-2"}], "nextPageToken": "page-2"}),
        ))
        .expect(1)
        .mount(&server)
        .await;
    Mock::given(query_param("nextPageToken", "page-2"))
        .respond_with(json_answer(json!({"issues": [{"key": "PROJ-3"}]})))
        .expect(1)
        .mount(&server)
        .await;
    server
}

/// Returns the values of a query parameter, one for each request that `server` got.
pub(super) async fn sent(server: &MockServer, name: &str) -> Vec<String> {
    let requests = server.received_requests().await.unwrap();
    requests
        .iter()
        .flat_map(|request| request.url.query_pairs().into_owned())
        .filter_map(|(key, value)| (key == name).then_some(value))
        .collect()
}

/// Returns the message for a request that fails, after a check that it and the debug text hide the credentials.
async fn failure(client: &Client) -> String {
    let error = client.load(&keys(&["PROJ-1"]), &[], None).await.unwrap_err();
    for text in [error.to_string(), format!("{error:?}"), format!("{client:?}")] {
        assert!(!text.contains(TOKEN) && !text.contains(ENCODED), "leaked in: {text}");
    }
    error.to_string()
}

#[tokio::test]
async fn no_keys_need_no_request() {
    let server = jira(json_answer(json!({"issues": []}))).await;
    assert_eq!(
        client(&server.uri()).load(&keys(&[]), &[], None).await.unwrap().issues,
        []
    );
    assert_eq!(server.received_requests().await.unwrap().len(), 0);
}

#[tokio::test]
async fn a_request_has_the_credentials_and_asks_only_for_the_fields_of_an_issue() {
    let server = MockServer::start().await;
    Mock::given(method("GET"))
        .and(path("/rest/api/3/search/jql"))
        .and(basic_auth(EMAIL, TOKEN))
        .and(header("accept", "application/json"))
        .and(header("user-agent", concat!("shipnotes/", env!("CARGO_PKG_VERSION"))))
        .and(query_param("jql", r#"key IN ("AB-2","PROJ-1")"#))
        .and(query_param("maxResults", "50"))
        .and(query_param("fields", "summary,status,created,project"))
        .respond_with(json_answer(json!({"issues": [{"key": "PROJ-1"}]})))
        .mount(&server)
        .await;
    let issues = client(&server.uri())
        .load(&keys(&["PROJ-1", "AB-2"]), &[], None)
        .await
        .unwrap()
        .issues;
    assert_eq!(issues.len(), 1);
}

#[tokio::test]
async fn an_issue_has_what_jira_sent_and_blanks_for_the_rest() {
    let server = jira(json_answer(json!({"issues": [
        {"key": "FE-1", "id": "1", "fields": {
            "summary": "Login",
            "status": {"name": "Done"},
            "project": {"key": "FE", "name": "Frontend"},
            "created": "2024-01-15T10:30:00.000+0200",
        }},
        {"key": "FE-2", "fields": {"summary": null, "status": null, "project": null, "created": "yesterday"}},
        {"key": "FE-3", "fields": {"status": {}, "project": {}}},
        {"key": "FE-4"},
        {"key": "FE-5", "fields": null},
        {"key": "FE-6", "fields": {"status": {"name": null}, "project": {"key": null, "name": null}}},
    ]})))
    .await;
    let blank = |key: &str| Issue {
        key: key.to_owned(),
        ..Issue::default()
    };
    let issues = client(&server.uri())
        .load(&keys(&["FE-1"]), &[], None)
        .await
        .unwrap()
        .issues;
    let expected = Issue {
        title: "Login".to_owned(),
        status: "Done".to_owned(),
        project: "FE".to_owned(),
        project_name: "Frontend".to_owned(),
        created: Timestamp::parse("2024-01-15T10:30:00+02:00"),
        ..blank("FE-1")
    };
    let blanks = ["FE-2", "FE-3", "FE-4", "FE-5", "FE-6"].map(blank);
    assert_eq!(issues[0], expected);
    assert_eq!(issues[1..], blanks);
}

#[tokio::test]
async fn a_null_list_of_issues_is_an_empty_result() {
    let server = jira(json_answer(json!({"issues": null}))).await;
    assert_eq!(
        client(&server.uri())
            .load(&keys(&["PROJ-1"]), &[], None)
            .await
            .unwrap()
            .issues,
        []
    );
}

#[tokio::test]
async fn a_moved_ticket_has_its_new_key_and_an_unknown_one_is_left_out() {
    let server = jira(json_answer(json!({"issues": [{"key": "NEW-7"}]}))).await;
    let issues = client(&server.uri())
        .load(&keys(&["OLD-1", "UTF-8"]), &[], None)
        .await
        .unwrap()
        .issues;
    let found: Vec<_> = issues.iter().map(|issue| issue.key.as_str()).collect();
    assert_eq!(found, ["NEW-7"]);
}

#[tokio::test]
async fn all_pages_are_read() {
    let server = paged_jira().await;
    let issues = client(&server.uri())
        .load(&keys(&["PROJ-1"]), &[], None)
        .await
        .unwrap()
        .issues;
    let found: Vec<_> = issues.iter().map(|issue| issue.key.as_str()).collect();
    assert_eq!(found, ["PROJ-1", "PROJ-2", "PROJ-3"]);
}

#[tokio::test]
async fn an_empty_page_or_an_empty_token_ends_the_pages() {
    for body in [
        json!({"issues": [], "nextPageToken": "more"}),
        json!({"issues": [{"key": "A-1"}], "nextPageToken": ""}),
    ] {
        let server = MockServer::start().await;
        // A second request gets status 404, so a client that asks again fails and does not loop.
        let once = Mock::given(any()).respond_with(json_answer(body)).up_to_n_times(1);
        once.mount(&server).await;
        client(&server.uri()).search_keys("x").await.unwrap();
        assert_eq!(server.received_requests().await.unwrap().len(), 1);
    }
}

#[tokio::test]
async fn fifty_one_keys_take_two_requests() {
    let server = jira(json_answer(json!({"issues": [{"key": "X-1"}]}))).await;
    let many: BTreeSet<String> = (10..61).map(|number| format!("X-{number}")).collect();
    let issues = client(&server.uri()).load(&many, &[], None).await.unwrap().issues;
    assert_eq!(issues.len(), 2);
    let mut queries = sent(&server, "jql").await;
    queries.sort(); // They run at the same time.
    assert_eq!(queries.len(), 2);
    assert!(queries[0].ends_with(r#""X-59")"#), "{queries:?}");
    assert_eq!(queries[1], r#"key IN ("X-60")"#);
}

#[test]
fn a_key_cannot_change_the_query() {
    assert_eq!(keys_query(&[r#"a"b"#, r"c\d"]), r#"key IN ("a\"b","c\\d")"#);
}

#[tokio::test]
async fn the_query_of_the_user_is_sent_as_written_and_asks_only_for_keys() {
    let server = paged_jira().await;
    let jql = "project = PROJ AND fixVersion = earliestUnreleasedVersion(PROJ) AND text ~ \"a+b & c\"";
    let found = client(&server.uri()).search_keys(jql).await.unwrap();
    assert_eq!(found, keys(&["PROJ-1", "PROJ-2", "PROJ-3"]));
    assert_eq!(sent(&server, "jql").await, [jql, jql]);
    assert_eq!(sent(&server, "fields").await, ["key", "key"]);
    assert_eq!(sent(&server, "maxResults").await, ["5000", "5000"]);
}

#[tokio::test]
async fn a_blank_query_needs_no_request() {
    let server = jira(json_answer(json!({"issues": [{"key": "A-1"}]}))).await;
    assert_eq!(client(&server.uri()).search_keys("  ").await.unwrap(), keys(&[]));
    assert_eq!(server.received_requests().await.unwrap().len(), 0);
}

#[tokio::test]
async fn a_path_and_a_slash_in_the_base_url_are_kept_apart() {
    for (suffix, expected) in [
        ("/", "/rest/api/3/search/jql"),
        ("/jira", "/jira/rest/api/3/search/jql"),
        ("/jira/?a=b#c", "/jira/rest/api/3/search/jql"),
    ] {
        let server = MockServer::start().await;
        Mock::given(path(expected))
            .respond_with(json_answer(json!({"issues": []})))
            .expect(1)
            .mount(&server)
            .await;
        let client = client(&format!("{}{suffix}", server.uri()));
        client.search_keys("x").await.unwrap();
        assert_eq!(sent(&server, "a").await, [""; 0]);
    }
}

#[tokio::test]
async fn every_error_status_has_its_own_help() {
    for (status, expected) in [
        (400, "The JQL query has a syntax error"),
        (401, "The API token has expired or been revoked"),
        (403, "lacks permission"),
        (404, "The Jira base URL is incorrect"),
        (429, "(rate limited)"),
        (503, "Check JIRA status page for service outages"),
    ] {
        let server = jira(ResponseTemplate::new(status)).await;
        let message = failure(&client(&server.uri())).await;
        assert!(message.contains(expected), "{message}");
    }
}

#[tokio::test]
async fn wrong_credentials_name_the_variables_to_check() {
    let message = failure(&client(&jira(ResponseTemplate::new(401)).await.uri())).await;
    for expected in [
        "Invalid JIRA credentials",
        "SHIPNOTES_JIRA_EMAIL",
        "SHIPNOTES_JIRA_TOKEN",
    ] {
        assert!(message.contains(expected), "{message}");
    }
}

#[tokio::test]
async fn an_error_status_shows_the_request_and_the_words_of_jira() {
    let body = json!({
        "errorMessages": ["An issue with key 'PROJ-1' does not exist for field 'key'."],
        "errors": {"b": "second", "a": "first"},
        "warningMessages": ["a remark"],
    });
    let server = jira(ResponseTemplate::new(400).set_body_json(body)).await;
    let message = failure(&client(&server.uri())).await;
    let expected = format!(
        "Jira API request failed with status 400 Bad Request

Request URL: {}/rest/api/3/search/jql
Issue keys requested: PROJ-1

Jira reported:
  • An issue with key 'PROJ-1' does not exist for field 'key'.
  • first
  • second
  • a remark

Possible causes:
",
        server.uri()
    );
    assert!(message.starts_with(&expected), "{message}");
}

#[tokio::test]
async fn a_failed_search_names_its_query() {
    let server = jira(ResponseTemplate::new(400)).await;
    let error = client(&server.uri())
        .search_keys("project = NOPE")
        .await
        .unwrap_err()
        .to_string();
    assert!(error.contains("\nJQL query: project = NOPE\n"), "{error}");
    assert!(!error.contains("credentials"), "{error}");
}

#[test]
fn a_long_list_of_keys_is_cut() {
    assert_eq!(
        describe_keys(&["A-1", "A-2", "A-3", "A-4", "A-5"]),
        "Issue keys requested: A-1, A-2, A-3, A-4, A-5"
    );
    assert_eq!(
        describe_keys(&["A-1", "A-2", "A-3", "A-4", "A-5", "A-6", "A-7"]),
        "Issue keys requested: A-1, A-2, A-3, A-4, A-5 (and 2 more)"
    );
}

#[tokio::test]
async fn a_wrong_value_in_a_ticket_is_named_with_its_field() {
    let server = jira(json_answer(
        json!({"issues": [{"key": "A-1", "fields": {"summary": 5}}]}),
    ))
    .await;
    let error = client(&server.uri())
        .load(&keys(&["A-1"]), &[], None)
        .await
        .unwrap_err();
    let message = error.to_string();
    // The position is where the fields of the ticket end in the whole answer.
    let expected = "the field summary: invalid type: integer `5`, expected a string at line 1 column 34";
    assert!(message.contains(expected), "{message}");
}

#[test]
fn an_answer_that_is_not_from_jira_is_shown_in_short() {
    let url = || "https://acme.example/rest".to_owned();
    let details = |body: &str| Error::rejected(StatusCode::BAD_GATEWAY, url(), "", body.as_bytes()).to_string();
    assert!(details(" \n").contains("The response is empty."));
    assert!(details("no\n  healthy upstream").contains("Response details:\nno healthy upstream\n"));
    assert!(details(&"é".repeat(200)).contains(&format!("\n{}\n", "é".repeat(200))));
    assert!(details(&"é".repeat(201)).contains(&format!("\n{}...\n", "é".repeat(200))));
    assert!(details("\n<!DOCTYPE html><p>secret page").contains("is a web page, not JSON."));
    assert!(!details("\n<!DOCTYPE html><p>secret page").contains("secret page"));
}

#[tokio::test]
async fn a_login_page_or_other_json_is_not_an_empty_result() {
    let long_text = format!("\"{}the end\"", "page ".repeat(300));
    for (body, expected) in [
        (
            "<html><body>Log in</body></html>",
            "The response is a web page, not JSON.",
        ),
        ("this is not json", "Response details:\nthis is not json"),
        ("{}", "missing field `issues`"),
        (&long_text, "invalid type: string"),
    ] {
        let server = jira(ResponseTemplate::new(200).set_body_string(body)).await;
        let message = failure(&client(&server.uri())).await;
        assert!(message.contains("did not answer as the Jira API does"), "{message}");
        assert!(message.contains(expected), "{message}");
        assert!(!message.contains("the end"), "{message}");
    }
}

#[tokio::test]
async fn a_redirect_to_another_site_never_gets_a_request() {
    let other = jira(json_answer(json!({"issues": []}))).await;
    let location = format!("{}/login?session=abc", other.uri());
    let server = jira(ResponseTemplate::new(302).insert_header("location", location)).await;
    let message = failure(&client(&server.uri())).await;
    assert!(message.contains(&format!("to {}. ", other.uri())), "{message}");
    assert!(!message.contains("session"), "{message}");
    assert_eq!(other.received_requests().await.unwrap().len(), 0);
}

#[tokio::test]
async fn a_redirect_on_the_same_site_is_followed_with_the_credentials() {
    let server = MockServer::start().await;
    Mock::given(path("/rest/api/3/search/jql"))
        .respond_with(ResponseTemplate::new(301).insert_header("location", "/jira/search"))
        .mount(&server)
        .await;
    Mock::given(path("/jira/search"))
        .and(basic_auth(EMAIL, TOKEN))
        .respond_with(json_answer(json!({"issues": [{"key": "A-1"}]})))
        .mount(&server)
        .await;
    assert_eq!(client(&server.uri()).search_keys("x").await.unwrap(), keys(&["A-1"]));
}

#[tokio::test]
async fn an_endless_redirect_is_an_error() {
    let server = jira(ResponseTemplate::new(302).insert_header("location", "/again")).await;
    let message = failure(&client(&server.uri())).await;
    assert!(message.contains("redirects too many times"), "{message}");
    assert_eq!(server.received_requests().await.unwrap().len(), MAX_HOPS);
}

#[test]
fn only_the_site_and_its_https_version_can_have_the_token() {
    for (site, target, expected) in [
        ("https://a.example", "https://a.example/x", true),
        ("http://a.example", "https://a.example/", true),
        ("https://a.example:8443", "http://a.example:8443/", false),
        ("https://a.example", "https://a.example:8443/", false),
        ("http://a.example", "http://a.example:81/", false),
        ("http://a.example", "https://b.example/", false),
        ("https://a.example", "https://sub.a.example/", false),
    ] {
        let parse = |url| Url::parse(url).unwrap();
        assert_eq!(
            may_have_token(&parse(site), &parse(target)),
            expected,
            "{site} to {target}"
        );
    }
}

#[tokio::test]
async fn a_site_that_cannot_be_reached_is_named_with_the_cause() {
    let address = TcpListener::bind("127.0.0.1:0").unwrap().local_addr().unwrap();
    let message = failure(&client(&format!("http://me:pass@{address}"))).await;
    assert!(
        message.starts_with(&format!("Failed to connect to Jira API at http://{address}/\n")),
        "{message}"
    );
    assert!(message.contains("onnect"), "{message}");
    assert!(message.contains("Verify DNS resolution for: 127.0.0.1"), "{message}");
    assert!(!message.contains("jql") && !message.contains("pass@"), "{message}");
}

#[tokio::test]
async fn a_site_without_tls_gives_a_connection_error() {
    let server = jira(json_answer(json!({"issues": []}))).await;
    let message = failure(&client(&server.uri().replace("http:", "https:"))).await;
    assert!(message.contains("Failed to connect to Jira API"), "{message}");
}

#[tokio::test]
async fn a_slow_answer_is_a_timeout() {
    let server = jira(json_answer(json!({"issues": []})).set_delay(Duration::from_secs(20))).await;
    let client = client_with(&server.uri(), Duration::from_millis(50), &[]).unwrap();
    let message = failure(&client).await;
    assert!(message.contains("operation timed out"), "{message}");
}

#[tokio::test]
async fn a_socks5_proxy_gets_the_host_name() {
    let listener = TcpListener::bind("127.0.0.1:0").unwrap();
    let proxy = format!("socks5://{}", listener.local_addr().unwrap());
    let (sender, receiver) = mpsc::channel();
    thread::spawn(move || {
        let (mut stream, _) = listener.accept().unwrap();
        let mut greeting = [0; 3];
        stream.read_exact(&mut greeting).unwrap();
        stream.write_all(&[5, 0]).unwrap();
        // The version, the command, a zero, the address type (3 is a name) and the length of the name.
        let mut request = [0; 5];
        stream.read_exact(&mut request).unwrap();
        assert_eq!(request[3], 3, "the proxy got an IP address");
        let mut name = vec![0; usize::from(request[4]) + 2];
        stream.read_exact(&mut name).unwrap();
        name.truncate(name.len() - 2);
        sender.send(String::from_utf8(name).unwrap()).unwrap();
    });
    let client = client_with("http://jira.invalid", TIMEOUT, &[("HTTP_PROXY", &proxy)]).unwrap();
    failure(&client).await;
    assert_eq!(receiver.recv_timeout(Duration::from_secs(5)).unwrap(), "jira.invalid");
}

#[test]
fn each_scheme_has_its_own_proxy_variable() {
    let found = |scheme: &str, variables: &[(&str, &str)]| proxy_for(scheme, environment(variables));
    let both = [
        ("HTTP_PROXY", "a:1"),
        ("HTTPS_PROXY", "http://me:pass@b:2"),
        ("ALL_PROXY", "http://c:3"),
    ];
    assert_eq!(found("http", &both).unwrap(), "a:1");
    assert_eq!(found("https", &both).unwrap(), "http://me:pass@b:2");
    let lower_case = [("HTTPS_PROXY", ""), ("https_proxy", "socks5://d:4")];
    assert_eq!(found("https", &lower_case).unwrap(), "socks5h://d:4");
    assert_eq!(found("https", &[("ALL_PROXY", "http://c:3")]), None);
}

#[test]
fn a_site_on_this_machine_needs_no_proxy() {
    for (host, expected) in [
        ("localhost:8080", false),
        ("LOCALHOST", false),
        ("127.0.0.1:8080", false),
        ("127.1.2.3", false),
        ("[::1]", false),
        ("localhost.example", true),
        ("10.0.0.1", true),
        ("[2001:db8::1]", true),
    ] {
        let site = Url::parse(&format!("http://{host}")).unwrap();
        let found = proxies(&site, environment(&[("HTTP_PROXY", "http://p:1")])).unwrap();
        assert_eq!(!found.is_empty(), expected, "{host}");
    }
}

#[test]
fn a_star_before_a_domain_in_no_proxy_means_its_subdomains() {
    assert_eq!(
        no_proxy_list(environment(&[("NO_PROXY", "*.a.example, b")])),
        ".a.example, b"
    );
    assert_eq!(no_proxy_list(environment(&[("NO_PROXY", ""), ("no_proxy", "*")])), "*");
    assert_eq!(no_proxy_list(environment(&[])), "");
}

#[tokio::test]
async fn a_site_in_no_proxy_is_asked_without_the_proxy() {
    let server = jira(json_answer(json!({"issues": []}))).await;
    // This address also reaches the server, but it is not a loopback one, so the proxy variables apply to it.
    let site = server.uri().replace("127.0.0.1", "0.0.0.0");
    let closed = TcpListener::bind("127.0.0.1:0").unwrap().local_addr().unwrap();
    let proxy = format!("http://me:{TOKEN}@{closed}");
    let through_proxy = client_with(&site, TIMEOUT, &[("HTTP_PROXY", &proxy)]).unwrap();
    failure(&through_proxy).await;
    let direct = client_with(&site, TIMEOUT, &[("HTTP_PROXY", &proxy), ("NO_PROXY", "0.0.0.0")]).unwrap();
    assert_eq!(direct.load(&keys(&["PROJ-1"]), &[], None).await.unwrap().issues, []);
}

#[test]
fn wrong_settings_are_named() {
    let message = |base_url, variables| {
        let error = client_with(base_url, TIMEOUT, variables).unwrap_err();
        error.to_string()
    };
    assert!(message("nonsense", &[]).contains("Jira: jira.base_url: relative URL"));
    assert!(message("mailto:me", &[]).contains("Jira: jira.base_url: it has no host"));
    let proxy = message("https://a.example", &[("HTTPS_PROXY", "socks5://me:hidden@[bad")]);
    assert!(proxy.contains("Jira: the proxy variable: "), "{proxy}");
    assert!(!proxy.contains("hidden"), "{proxy}");
}

#[test]
fn a_client_needs_no_other_setup() {
    let token = Secret::new(TOKEN);
    for base_url in ["https://a.example", "HTTP://a.example"] {
        let connection = Connection {
            base_url,
            email: EMAIL,
            token: &token,
        };
        assert!(Client::new(connection).is_ok());
    }
}

/// Starts to load, and checks that `server` gets exactly the `expected` queries, in any order, before any late answer.
async fn assert_first_queries(server: &MockServer, asked: &[&str], fields: &[JiraField], expected: &[&str]) {
    let (client, asked) = (client(&server.uri()), keys(asked));
    let watch = async {
        while server.received_requests().await.unwrap().len() < expected.len() {
            tokio::time::sleep(Duration::from_millis(5)).await;
        }
        // Time for a request that must not come yet.
        tokio::time::sleep(Duration::from_millis(100)).await;
    };
    let load = tokio::time::timeout(LATE, async {
        tokio::select! {
            loaded = client.load(&asked, fields, Some("the filter")) => panic!("it did not wait: {loaded:?}"),
            () = watch => {}
        }
    });
    load.await.unwrap();
    let requests = server.received_requests().await.unwrap();
    let mut found: Vec<String> = requests
        .iter()
        .map(|request| {
            let query = request.url.query_pairs().find(|(name, _)| name == "jql");
            query.map_or_else(|| request.url.path().to_owned(), |(_, jql)| jql.into_owned())
        })
        .collect();
    found.sort();
    assert_eq!(found, expected);
}

/// The delay of an answer that a test does not wait for.
const LATE: Duration = Duration::from_secs(20);

#[tokio::test]
async fn at_most_five_requests_for_tickets_run_beside_the_filter_query() {
    let server = jira(json_answer(json!({"issues": []})).set_delay(LATE)).await;
    let many: Vec<String> = (1000..1400).map(|number| format!("A-{number}")).collect();
    let many: Vec<&str> = many.iter().map(String::as_str).collect();
    let mut expected: Vec<String> = many.chunks(50).take(5).map(keys_query).collect();
    expected.push("the filter".to_owned());
    let expected: Vec<&str> = expected.iter().map(String::as_str).collect();
    assert_first_queries(&server, &many, &[], &expected).await;
}

#[tokio::test]
async fn the_tickets_of_the_filter_do_not_wait_for_those_of_the_commits() {
    let server = MockServer::start().await;
    Mock::given(query_param("jql", "the filter"))
        .respond_with(json_answer(json!({"issues": [{"key": "A-1"}, {"key": "B-1"}]})))
        .mount(&server)
        .await;
    let late = json_answer(json!({"issues": []})).set_delay(LATE);
    Mock::given(any()).respond_with(late).mount(&server).await;
    let expected = [r#"key IN ("A-1")"#, r#"key IN ("B-1")"#, "the filter"];
    assert_first_queries(&server, &["A-1"], &[], &expected).await;
}

#[tokio::test]
async fn the_filter_query_does_not_wait_for_the_list_of_fields() {
    let server = jira(json_answer(json!([])).set_delay(LATE)).await;
    let entry = JiraField {
        alias: "flagged".to_owned(),
        field: "Flagged".to_owned(),
        source: crate::config::Source::Variable("FIELDS".to_owned()),
    };
    let expected = ["/rest/api/3/field", "the filter"];
    assert_first_queries(&server, &["A-1"], &[entry], &expected).await;
}

#[tokio::test]
async fn the_result_does_not_depend_on_which_answer_comes_first() {
    let first: BTreeSet<String> = (1000..1051).map(|number| format!("A-{number}")).collect();
    for late in ["A-1000", "A-1050", "the filter"] {
        let server = MockServer::start().await;
        for (word, key) in [
            ("A-1000", "A-1000"),
            ("A-1050", "A-1050"),
            ("B-1", "B-1"),
            ("the filter", "B-1"),
        ] {
            let delay = Duration::from_millis(if word == late { 150 } else { 0 });
            Mock::given(query_param_contains("jql", word))
                .respond_with(json_answer(json!({"issues": [{"key": key}]})).set_delay(delay))
                .expect(1)
                .mount(&server)
                .await;
        }
        let client = client(&server.uri());
        let loaded = client.load(&first, &[], Some("the filter")).await.unwrap();
        let found: Vec<_> = loaded.issues.iter().map(|issue| issue.key.as_str()).collect();
        assert_eq!(found, ["A-1000", "A-1050", "B-1"], "late: {late}");
        assert_eq!(loaded.filter_keys, Some(keys(&["B-1"])));
    }
}
