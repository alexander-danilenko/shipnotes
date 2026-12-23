//! Runs with Jira on, against a local server.

use std::io::{BufRead as _, BufReader};

use tokio::runtime::{Builder, Runtime};
use wiremock::matchers::{any, basic_auth, path, query_param};
use wiremock::{Mock, MockServer, ResponseTemplate};

use super::*;

const EMAIL: &str = "ci@example.com";
const TOKEN: &str = "s3cret-token";
/// The credentials as the `Authorization` header holds them.
const ENCODED: &str = "Y2lAZXhhbXBsZS5jb206czNjcmV0LXRva2Vu";
const QUERY: &str = "fixVersion = 2";

const CONFIG: &str = r#"
groups = [{ name = "Release" }, { name = "Outside" }]
routing = [
  { ticket_filter_match = true, actions = [{ add_group = "Release" }] },
  { ticket_filter_match = false, actions = [{ add_group = "Outside" }] },
]
[jira]
enabled = true
commit_subject_regex = '/^FE-[0-9]+/'
"#;

/// A local Jira.
struct Jira {
    /// Runs the calls to the server, which has its own thread.
    runtime: Runtime,
    /// The server. It answers 404 to a request that it does not know.
    server: MockServer,
}

impl Jira {
    /// Starts a server that knows no request yet.
    fn start() -> Fallible<Self> {
        let runtime = Builder::new_current_thread().enable_all().build()?;
        let server = runtime.block_on(MockServer::start());
        Ok(Self { runtime, server })
    }

    /// Answers a query of this account with the tickets `keys`.
    fn answer(&self, jql: &str, keys: &[&str]) {
        let issues: Vec<Value> = keys
            .iter()
            .map(|key| {
                json!({ "key": key, "fields": {
                    "summary": format!("Title of {key}"),
                    "status": { "name": "Done" },
                }})
            })
            .collect();
        let answer = ResponseTemplate::new(200).set_body_json(json!({ "issues": issues }));
        let mock = Mock::given(basic_auth(EMAIL, TOKEN)).and(query_param("jql", jql));
        self.mount(mock.respond_with(answer));
    }

    /// Adds an answer.
    fn mount(&self, mock: Mock) {
        self.runtime.block_on(mock.mount(&self.server));
    }

    /// Returns the queries that the server got, in alphabetical order. A request without a query gives its path.
    fn queries(&self) -> Fallible<Vec<String>> {
        let requests = self.runtime.block_on(self.server.received_requests());
        let mut queries: Vec<String> = requests
            .ok_or("the server records no requests")?
            .iter()
            .map(|request| {
                let mut pairs = request.url.query_pairs().into_owned();
                let query = pairs.find_map(|(name, value)| (name == "jql").then_some(value));
                query.unwrap_or_else(|| request.url.path().to_owned())
            })
            .collect();
        queries.sort();
        Ok(queries)
    }

    /// Prepares a run that uses this server. Only the environment has the token.
    fn shipnotes(&self, fixture: &Fixture, arguments: &[&str]) -> Command {
        let mut command = fixture.shipnotes(arguments);
        command.envs([
            ("SHIPNOTES_JIRA_BASE_URL", self.server.uri().as_str()),
            ("SHIPNOTES_JIRA_EMAIL", EMAIL),
            ("SHIPNOTES_JIRA_TOKEN", TOKEN),
        ]);
        command
    }

    /// Runs the binary with this server, and checks that the token is in no output and in no file.
    fn run(&self, fixture: &Fixture, arguments: &[&str]) -> Fallible<Run> {
        let run = Run::of(&mut self.shipnotes(fixture, arguments))?;
        let mut texts = vec![run.stdout.clone(), run.stderr.clone()];
        for entry in fs::read_dir(&fixture.repo)? {
            let path = entry?.path();
            if path.is_file() {
                texts.push(fs::read_to_string(path)?);
            }
        }
        for text in texts {
            assert!(!text.contains(TOKEN) && !text.contains(ENCODED), "leaked in: {text}");
        }
        Ok(run)
    }
}

/// Makes a repository with [`CONFIG`] and one more commit for each of `subjects`.
fn fixture(subjects: &[&str]) -> Fallible<Fixture> {
    let fixture = Fixture::new()?;
    fixture.write(".shipnotes.toml", CONFIG)?;
    for subject in subjects {
        fixture.commit(subject)?;
    }
    Ok(fixture)
}

/// The flag that sets the filter query to [`QUERY`].
fn filter() -> String {
    format!("--jira.filter.jql={QUERY}")
}

#[test]
fn the_filter_marks_the_tickets_of_the_release_and_finds_the_missing_ones() -> Fallible {
    let jira = Jira::start()?;
    jira.answer(r#"key IN ("FE-1","FE-2")"#, &["FE-1", "FE-2"]);
    jira.answer(QUERY, &["FE-1", "FE-3"]);
    jira.answer(r#"key IN ("FE-3")"#, &["FE-3"]);
    let fixture = fixture(&["FE-1: in", "FE-2: out"])?;

    let arguments = [&filter(), "--fail_on=[\"missing_tickets\"]", "--format=json"];
    let run = jira.run(&fixture, &arguments)?;

    assert_eq!(run.code, Some(2), "{}", run.stderr);
    assert!(run.stderr.contains(": FE-3 Title of FE-3\n"), "{}", run.stderr);
    assert!(
        !run.stderr.contains("Jira returned") && !run.stderr.contains("did not"),
        "{}",
        run.stderr
    );
    let notes: Value = serde_json::from_str(&fixture.read("SHIPNOTES.json")?)?;
    let ticket = |key: &str| {
        let ticket = &notes["tickets"][key];
        json!([ticket["title"], ticket["match_filter"], ticket["missing_in_range"]])
    };
    assert_eq!(ticket("FE-1"), json!(["Title of FE-1", true, false]));
    assert_eq!(ticket("FE-2"), json!(["Title of FE-2", false, false]));
    assert_eq!(ticket("FE-3"), json!(["Title of FE-3", true, true]));
    assert_eq!(notes["missing_tickets"], json!(["FE-3"]));
    assert_eq!(notes["groups"]["Release"]["tickets_order"], json!(["FE-1"]));
    assert_eq!(notes["groups"]["Outside"]["tickets_order"], json!(["FE-2"]));
    assert_eq!(notes["run"]["jira_filter_jql"], QUERY);
    assert_eq!(notes["jira_url"], jira.server.uri());
    let filter_url = format!("{}/issues/?jql=fixVersion+%3D+2", jira.server.uri());
    assert_eq!(notes["run"]["jira_filter_url"], filter_url);
    assert_eq!(
        jira.queries()?,
        [QUERY, r#"key IN ("FE-1","FE-2")"#, r#"key IN ("FE-3")"#]
    );
    Ok(())
}

#[test]
fn gate_failures_name_the_commits_of_the_rules_then_the_ungrouped_ones_then_the_missing_tickets() -> Fallible {
    let jira = Jira::start()?;
    jira.answer(r#"key IN ("FE-1","FE-2")"#, &["FE-1", "FE-2"]);
    jira.answer(QUERY, &["FE-1", "FE-3"]);
    jira.answer(r#"key IN ("FE-3")"#, &["FE-3"]);
    let fixture = fixture(&["FE-1: in", "FE-2: out"])?;
    let arguments = [
        "HEAD~3",
        &filter(),
        r#"--routing^=[{"ticket_filter_match":false,"actions":[{"fail":"not in this release"}]}]"#,
        r#"--fail_on=["missing_tickets","ungrouped"]"#,
        "--format=json",
    ];

    let run = jira.run(&fixture, &arguments)?;

    assert_eq!(run.code, Some(2), "{}", run.stderr);
    let (out, chore) = (
        fixture.git(&["rev-parse", "HEAD"])?,
        fixture.git(&["rev-parse", "HEAD~2"])?,
    );
    let missing = "ticket is in the Jira filter but no commit in the range carries it";
    let notes: Value = serde_json::from_str(&fixture.read("SHIPNOTES.json")?)?;
    assert_eq!(
        notes["gate_failures"],
        json!([
            { "check": "rule", "reason": "not in this release", "commit": out, "ticket": "" },
            { "check": "ungrouped", "reason": "commit is in no group", "commit": chore, "ticket": "" },
            { "check": "missing_tickets", "reason": missing, "commit": "", "ticket": "FE-3" },
        ])
    );
    let expected = format!(
        "\n🚫 Release gate failed (3)\n   not in this release: {out:.7} FE-2: out\n   \
        commit is in no group: {chore:.7} chore: c\n   {missing}: FE-3 Title of FE-3\n"
    );
    assert!(run.stderr.ends_with(&expected), "{}", run.stderr);
    Ok(())
}

#[test]
fn a_run_with_nothing_to_ask_sends_no_request() -> Fallible {
    let jira = Jira::start()?;
    // A blank query is no query.
    let run = jira.run(&fixture(&[])?, &["--jira.filter.jql= "])?;
    assert_eq!(run.code, Some(0), "{}", run.stderr);
    assert!(!run.stderr.contains("tickets"), "{}", run.stderr);

    // With Jira off, the query and the links to Jira are not in the notes either.
    let arguments = [
        &filter(),
        "--jira.enabled=false",
        "--routing=[]",
        "--format=json",
        "-o",
        "-",
    ];
    let run = jira.run(&fixture(&["FE-1: a"])?, &arguments)?;
    assert_eq!(run.code, Some(0), "{}", run.stderr);
    assert!(!run.stderr.contains("jira.filter.jql"), "{}", run.stderr);
    let notes: Value = serde_json::from_str(&run.stdout)?;
    assert_eq!(notes["run"]["jira_filter_jql"], "");
    assert_eq!(notes["run"]["jira_filter_url"], "");
    assert_eq!(notes["jira_url"], "");
    assert_eq!(notes["tickets"], json!({}));

    assert_eq!(jira.queries()?, [""; 0]);
    Ok(())
}

#[test]
fn a_query_that_matches_nothing_puts_every_ticket_outside_with_a_warning() -> Fallible {
    let jira = Jira::start()?;
    jira.answer(r#"key IN ("FE-1")"#, &["FE-1"]);
    jira.answer(QUERY, &[]);

    let run = jira.run(&fixture(&["FE-1: a"])?, &[&filter(), "-o", "-"])?;

    assert_eq!(run.code, Some(0), "{}", run.stderr);
    assert!(
        run.stderr.contains("⚠️  jira.filter.jql matched no tickets"),
        "{}",
        run.stderr
    );
    assert!(run.stdout.contains("### Outside"), "{}", run.stdout);
    Ok(())
}

#[test]
fn no_ticket_at_all_gets_a_warning_about_the_credentials() -> Fallible {
    let jira = Jira::start()?;
    jira.answer(r#"key IN ("FE-1","FE-2")"#, &[]);

    let run = jira.run(&fixture(&["FE-1: a", "FE-2: b"])?, &[])?;

    assert_eq!(run.code, Some(0), "{}", run.stderr);
    let warning = "⚠️  Jira returned no tickets. Check that jira.email and jira.token belong together, and that this \
        account can see the tickets: FE-1, FE-2\n";
    assert!(run.stderr.contains(warning), "{}", run.stderr);
    Ok(())
}

#[test]
fn a_refused_request_stops_the_run_with_the_reason_of_jira() -> Fallible {
    let jira = Jira::start()?;
    let refusal = json!({ "errorMessages": ["Client must be authenticated"] });
    jira.mount(Mock::given(any()).respond_with(ResponseTemplate::new(401).set_body_json(refusal)));
    let fixture = fixture(&["FE-1: a"])?;

    let run = jira.run(&fixture, &[])?;

    assert_eq!(run.code, Some(1));
    assert!(run.stderr.contains("status 401"), "{}", run.stderr);
    assert!(run.stderr.contains("Client must be authenticated"), "{}", run.stderr);
    assert!(!fixture.repo.join("SHIPNOTES.md").exists());
    Ok(())
}

#[test]
fn a_configured_field_is_in_every_ticket_and_its_problems_come_in_one_warning() -> Fallible {
    let jira = Jira::start()?;
    let list = json!([{ "id": "customfield_1", "name": "Points" }]);
    let list = Mock::given(path("/rest/api/3/field")).respond_with(ResponseTemplate::new(200).set_body_json(list));
    jira.mount(list.expect(1));
    jira.answer(QUERY, &["FE-2"]);
    for (key, points) in [("FE-1", json!(3.0)), ("FE-2", json!({ "id": "7" }))] {
        let issue = json!({ "key": key, "fields": { "summary": "Title", "customfield_1": points } });
        let answer = ResponseTemplate::new(200).set_body_json(json!({ "issues": [issue] }));
        let asked = Mock::given(query_param("jql", format!("key IN (\"{key}\")")))
            .and(query_param("fields", "summary,status,created,project,customfield_1"));
        jira.mount(asked.respond_with(answer));
    }
    let fields = r#"--jira.fields=[{"points":"Points"},{"team":"Team"},{"Bad":"Points"}]"#;
    let fixture = fixture(&["FE-1: a"])?;

    let run = jira.run(&fixture, &[fields, &filter(), "--format=json", "-o", "-"])?;

    assert_eq!(run.code, Some(0), "{}", run.stderr);
    let notes: Value = serde_json::from_str(&run.stdout)?;
    assert_eq!(notes["ticket_fields_order"], json!(["points", "team"]));
    assert_eq!(notes["tickets"]["FE-1"]["fields"], json!({ "points": "3", "team": "" }));
    assert_eq!(notes["tickets"]["FE-2"]["fields"], json!({ "points": "", "team": "" }));
    let warning = "⚠️  Some fields in jira.fields are skipped, or are blank on some tickets:\n   - Bad (flag \
        --jira.fields=): this entry is skipped, because a template cannot read the alias.";
    assert_eq!(run.stderr.matches(warning).count(), 1, "{}", run.stderr);
    for problem in ["points", "team"] {
        let line = format!("\n   - {problem} (flag --jira.fields=): ");
        assert_eq!(run.stderr.matches(&line).count(), 1, "{}", run.stderr);
    }

    // Without tickets there is no request, but the config is still wrong.
    let run = jira.run(&self::fixture(&[])?, &[fields])?;
    assert_eq!(run.code, Some(0), "{}", run.stderr);
    assert!(run.stderr.contains(warning), "{}", run.stderr);
    jira.runtime.block_on(jira.server.verify());
    Ok(())
}

#[test]
fn a_run_that_jira_stops_still_warns_about_the_configured_fields() -> Fallible {
    let jira = Jira::start()?;
    let list = Mock::given(path("/rest/api/3/field"));
    jira.mount(list.respond_with(ResponseTemplate::new(200).set_body_json(json!([]))));
    jira.mount(Mock::given(path("/rest/api/3/search/jql")).respond_with(ResponseTemplate::new(400)));

    let fields = r#"--jira.fields=[{"team":"Team"},{"Bad":"Points"}]"#;
    let run = jira.run(&fixture(&["FE-1: a"])?, &[fields])?;

    assert_eq!(run.code, Some(1), "{}", run.stderr);
    assert!(run.stderr.contains("status 400"), "{}", run.stderr);
    for alias in ["Bad", "team"] {
        let line = format!("\n   - {alias} (flag --jira.fields=): ");
        assert_eq!(run.stderr.matches(&line).count(), 1, "{}", run.stderr);
    }
    Ok(())
}

#[cfg(unix)]
#[test]
fn ctrl_c_stops_a_run_that_waits_for_a_rate_limit_and_said_so() -> Fallible {
    let jira = Jira::start()?;
    let refusal = ResponseTemplate::new(429).insert_header("retry-after", "55");
    jira.mount(Mock::given(any()).respond_with(refusal));
    let fixture = fixture(&["FE-1: a"])?;
    let mut run = Running::start(&mut jira.shipnotes(&fixture, &[]))?;
    let mut messages = BufReader::new(run.0.stderr.take().ok_or("stderr is not captured")?);
    let reader = thread::spawn(move || {
        let mut text = String::new();
        while !text.contains("Jira limits the requests") && messages.read_line(&mut text)? > 0 {}
        Ok((text, messages))
    });
    let start = Instant::now();
    wait_until("the run waits", || Ok(reader.is_finished()))?;
    let (text, messages) = joined(reader)?;
    assert!(
        text.ends_with("so this run waits 55 s and then tries again. It can wait more than once.\n"),
        "{text}"
    );

    unix::signal(&run, "-INT")?;

    assert_eq!(run.finish()?.code, Some(1));
    assert_eq!(
        joined(read_to_end(messages))?,
        "💥 stopped by a signal before the run was complete\n"
    );
    assert!(
        start.elapsed() < Duration::from_secs(40),
        "it waited for the end of the pause"
    );
    assert_eq!(jira.queries()?.len(), 1);
    Ok(())
}

#[cfg(unix)]
#[test]
fn ctrl_c_stops_a_run_that_waits_for_both_first_requests() -> Fallible {
    let jira = Jira::start()?;
    let late = ResponseTemplate::new(200).set_delay(LIMIT);
    jira.mount(Mock::given(any()).respond_with(late));
    let fixture = fixture(&["FE-1: a"])?;

    let mut run = Running::start(&mut jira.shipnotes(&fixture, &[&filter()]))?;
    // The query does not wait for the tickets of the commits.
    wait_until("both requests wait", || {
        if let Some(status) = run.0.try_wait()? {
            return Err(format!("the run ended before both requests: {status}").into());
        }
        Ok(jira.queries()?.len() == 2)
    })?;
    let start = Instant::now();
    unix::signal(&run, "-INT")?;

    let run = run.finish()?;
    assert_eq!(run.code, Some(1), "{}", run.stderr);
    assert!(run.stderr.contains("💥 stopped by a signal"), "{}", run.stderr);
    assert!(
        start.elapsed() < Duration::from_secs(20),
        "it waited for the time limit of a request"
    );
    assert!(!fixture.repo.join("SHIPNOTES.md").exists());
    Ok(())
}

#[test]
fn the_ticket_keys_become_links_in_the_notes_but_not_for_the_rules() -> Fallible {
    let jira = Jira::start()?;
    jira.answer(r#"key IN ("FE-1")"#, &["FE-1"]);
    let fixture = fixture(&["FE-1: in, but not FE-2"])?;

    let run = jira.run(&fixture, &["--preprocessors=[\"jira_markdown_links\"]", "-o", "-"])?;

    let link = format!("[FE-1]({}/browse/FE-1): in, but not FE-2", jira.server.uri());
    assert!(run.stdout.contains(&link), "{}{}", run.stdout, run.stderr);
    assert!(run.stdout.contains("### Release"), "{}", run.stdout);

    let run = jira.run(&fixture, &["-o", "-"])?;
    assert!(run.stdout.contains(" FE-1: in, but not FE-2"), "{}", run.stdout);
    assert!(run.stderr.contains("Loading tickets from "), "{}", run.stderr);
    assert!(
        !run.stderr.contains("jira.filter.jql"),
        "there is no query: {}",
        run.stderr
    );
    Ok(())
}
