use serde_json::json;
use tokio::time::timeout;
use wiremock::matchers::any;
use wiremock::{Mock, MockServer, ResponseTemplate};

use super::*;
use crate::jira::tests::{client, json_answer, keys};
use crate::jira::{Client, Error};

/// Starts a Jira that refuses the first `times` requests with `refusal`, and then has the ticket `A-1`.
async fn limited_jira(refusal: ResponseTemplate, times: u64) -> MockServer {
    let server = MockServer::start().await;
    let refuse = Mock::given(any()).respond_with(refusal).up_to_n_times(times);
    refuse.mount(&server).await;
    let answer = json_answer(json!({"issues": [{"key": "A-1"}]}));
    Mock::given(any()).respond_with(answer).mount(&server).await;
    server
}

/// Asks for `A-1`. Returns how many tickets came, or the error, and how many requests that took.
async fn ask(client: &Client, server: &MockServer) -> (Result<usize, Error>, usize) {
    let asked = keys(&["A-1"]);
    let load = client.load(&asked, &[], None);
    let loaded = timeout(Duration::from_secs(10), load)
        .await
        .expect("no test waits this long");
    let requests = server.received_requests().await.unwrap().len();
    let loaded = loaded.map(|loaded| loaded.issues.len());
    (loaded.map_err(|failed| failed.error), requests)
}

#[test]
fn a_pause_is_as_long_as_jira_asks_and_doubles_when_jira_does_not_say() {
    let first = Duration::from_secs(1);
    for (retry_after, retries, expected) in [
        (Some("30"), 0, 30),
        (Some(" 1 "), 0, 1),
        (None, 0, 1),
        (None, 3, 8),
        // The same short time again and again does not help.
        (Some("1"), 2, 4),
        (Some("0"), 0, 1),
        // Jira sends no date and no fraction.
        (Some("Wed, 21 Oct 2026 07:28:00 GMT"), 1, 2),
        (Some("-1"), 0, 1),
    ] {
        let expected = Duration::from_secs(expected);
        assert_eq!(
            wait(retry_after, first, retries),
            expected,
            "{retry_after:?}, {retries}"
        );
    }
}

#[tokio::test(start_paused = true)]
async fn the_longest_pause_is_a_minute() {
    let pause = Pause::new(Duration::from_secs(1));
    pause.start(Some("60"), 0).unwrap();
    pause.start(Some("61"), 0).unwrap_err();
}

#[tokio::test(start_paused = true)]
async fn a_short_pause_does_not_end_a_longer_one() {
    let pause = Pause::new(Duration::from_secs(1));
    let start = Instant::now();
    pause.start(Some("40"), 0).unwrap();
    pause.start(Some("2"), 0).unwrap();
    pause.over().await;
    assert!(start.elapsed() >= Duration::from_secs(40), "{:?}", start.elapsed());
}

#[tokio::test(start_paused = true)]
async fn a_pause_that_gets_longer_holds_the_requests_that_wait_already() {
    let pause = Pause::new(Duration::from_secs(1));
    let start = Instant::now();
    pause.start(Some("10"), 0).unwrap();
    let longer = async {
        tokio::time::sleep(Duration::from_secs(5)).await;
        pause.start(Some("50"), 0).unwrap();
    };
    tokio::join!(pause.over(), longer);
    assert!(start.elapsed() >= Duration::from_secs(55), "{:?}", start.elapsed());
}

#[tokio::test]
async fn a_limited_request_is_sent_again_until_jira_answers() {
    for refusal in [
        ResponseTemplate::new(429).insert_header("retry-after", "0"),
        ResponseTemplate::new(429),
        ResponseTemplate::new(503).insert_header("retry-after", "0"),
    ] {
        let server = limited_jira(refusal, 4).await;
        let (loaded, requests) = ask(&client(&server.uri()), &server).await;
        assert_eq!((loaded.unwrap(), requests), (1, 5));
    }
}

#[tokio::test]
async fn after_four_more_tries_the_error_says_so_and_shows_the_answer() {
    let refusal = ResponseTemplate::new(429).set_body_json(json!({"errorMessages": ["Rate limit exceeded"]}));
    let server = limited_jira(refusal, 5).await;
    let (loaded, requests) = ask(&client(&server.uri()), &server).await;
    let message = loaded.unwrap_err().to_string();
    assert!(
        message.starts_with("Jira still refuses the request after 4 more tries.\n\nJira API request failed with"),
        "{message}"
    );
    assert!(message.contains("  • Rate limit exceeded\n"), "{message}");
    assert_eq!(requests, 5);
}

#[tokio::test]
async fn a_wait_that_is_too_long_is_an_error_at_once() {
    let server = limited_jira(ResponseTemplate::new(429).insert_header("retry-after", "61"), 1).await;
    let (loaded, requests) = ask(&client(&server.uri()), &server).await;
    let message = loaded.unwrap_err().to_string();
    let expected = "Jira asks for a wait of 61 seconds, and shipnotes waits at most 60.\n\n";
    assert!(message.starts_with(expected), "{message}");
    assert_eq!(requests, 1);
}

#[tokio::test]
async fn a_server_that_is_down_is_not_asked_again() {
    let server = limited_jira(ResponseTemplate::new(503), 1).await;
    let (loaded, requests) = ask(&client(&server.uri()), &server).await;
    assert!(loaded.is_err());
    assert_eq!(requests, 1);
}

#[tokio::test]
async fn one_limited_request_stops_the_others_and_tells_the_caller_how_long() {
    let server = MockServer::start().await;
    let refusal = ResponseTemplate::new(429).insert_header("retry-after", "50");
    let refuse = Mock::given(any()).respond_with(refusal).up_to_n_times(1);
    refuse.mount(&server).await;
    // These answers come after the refusal, and each one makes room for a waiting request.
    let answer = json_answer(json!({"issues": []})).set_delay(Duration::from_millis(100));
    Mock::given(any()).respond_with(answer).mount(&server).await;
    let client = client(&server.uri());
    let many = (0..500).map(|number| format!("A-{number}")).collect();

    let watch = async {
        let wait = client.paused().await.unwrap();
        assert!((49..=50).contains(&wait.as_secs()), "{wait:?}");
        tokio::time::sleep(Duration::from_millis(300)).await;
    };
    tokio::select! {
        loaded = client.load(&many, &[], None) => panic!("it did not wait: {loaded:?}"),
        () = watch => {}
    }

    assert_eq!(server.received_requests().await.unwrap().len(), 5);
}
