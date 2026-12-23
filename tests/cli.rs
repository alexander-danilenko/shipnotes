//! Runs the built `shipnotes` binary end to end on temporary repositories.

use std::error::Error;
use std::io::Read;
use std::path::{Path, PathBuf};
use std::process::{Child, Command, Stdio};
use std::thread::{self, JoinHandle};
use std::time::{Duration, Instant};
use std::{env, fs, io};

use serde_json::{Value, json};
use tempfile::TempDir;

#[path = "cli/init.rs"]
mod init;
#[path = "cli/jira.rs"]
mod jira;
#[path = "cli/readme.rs"]
mod readme;

/// What a test and its helpers return.
type Fallible<T = ()> = Result<T, Box<dyn Error>>;

/// How long a test waits for a process before it fails and kills the process. A run takes less than a second.
const LIMIT: Duration = Duration::from_secs(60);

/// Sorts three types of commits into groups.
const CONFIG: &str = r#"
groups = [{ name = "Features" }, { name = "Fixes" }, { name = "Chores" }]
routing = [
  { subject = '/^feat/', actions = [{ add_group = "Features" }] },
  { subject = '/^fix/', actions = [{ add_group = "Fixes" }] },
  { subject = '/^chore/', actions = [{ add_group = "Chores" }] },
]
"#;

/// Starts the binary `$0` with the arguments of the script, and keeps the process id.
///
/// The limit is 60 seconds of processor time, so a binary that loops stops also when a signal ended the test before it
/// could kill the binary. Perl then unblocks every signal: a process gets the blocked signals of its parent, so when
/// the program that started the tests blocks SIGINT, the binary would never see the signal that a test sends.
/// Section 9 of ARCHITECTURE.md tells why the binary does not unblock them itself.
const START: &str = r#"
ulimit -t 60 && exec /usr/bin/perl -MPOSIX -e '
    sigprocmask(SIG_SETMASK, POSIX::SigSet->new) && exec { $ARGV[0] } @ARGV;
    die "could not start $ARGV[0]: $!\n";
' "$0" "$@"
"#;

/// Turns the GitHub links on for one run.
const GITHUB_LINKS: &str = r#"--preprocessors=["github_markdown_links"]"#;

/// A repository with a tagged release on its remote, and the commits `feat: a`, `fix: b` and `chore: c` after it.
struct Fixture {
    /// The home folder of the run. Dropping it deletes everything.
    root: TempDir,
    /// The folder of the repository.
    repo: PathBuf,
}

impl Fixture {
    /// Makes the repository, with [`CONFIG`].
    fn new() -> Fallible<Self> {
        let root = TempDir::new()?;
        // The paths in the messages have no symlinks, but the temporary folder of macOS is behind one.
        let repo = root.path().canonicalize()?.join("repo");
        fs::create_dir(&repo)?;
        let fixture = Self { root, repo };
        fixture.git(&["init", "--quiet", "--bare", "../remote.git"])?;
        fixture.git(&["init", "--quiet", "-b", "main"])?;
        fixture.git(&["remote", "add", "origin", "../remote.git"])?;
        fixture.commit("initial")?;
        fixture.git(&["tag", "v1.0.0"])?;
        fixture.git(&["push", "--quiet", "origin", "main", "v1.0.0"])?;
        for subject in ["feat: a", "fix: b", "chore: c"] {
            fixture.commit(subject)?;
        }
        fixture.write(".shipnotes.toml", CONFIG)?;
        Ok(fixture)
    }

    /// Prepares a program in the repository, without the settings of the developer.
    fn command(&self, program: &str) -> Command {
        let mut command = Command::new(program);
        for (name, _) in env::vars_os() {
            let text = name.to_string_lossy();
            if text.starts_with("GIT_") || text.starts_with("SHIPNOTES_") || text == "NO_COLOR" {
                command.env_remove(&name);
            }
        }
        command.current_dir(&self.repo).envs([
            ("GIT_CONFIG_GLOBAL", "/dev/null"),
            ("XDG_CONFIG_HOME", "/dev/null"),
            ("GIT_CONFIG_NOSYSTEM", "1"),
            ("GIT_AUTHOR_NAME", "Test User"),
            ("GIT_AUTHOR_EMAIL", "test@example.com"),
            ("GIT_COMMITTER_NAME", "Test User"),
            ("GIT_COMMITTER_EMAIL", "test@example.com"),
        ]);
        command.env("HOME", self.root.path());
        command.env("GIT_CEILING_DIRECTORIES", env::temp_dir());
        command
    }

    /// Prepares the binary in the repository. On Unix, [`START`] starts it.
    fn shipnotes(&self, arguments: &[&str]) -> Command {
        let binary = env!("CARGO_BIN_EXE_shipnotes");
        let mut command = if cfg!(unix) {
            let mut shell = self.command("/bin/sh");
            // Perl would complain about an unknown locale on the stderr of the binary.
            shell.args(["-c", START, binary]).env("PERL_BADLANG", "0");
            shell
        } else {
            self.command(binary)
        };
        command.args(arguments);
        command
    }

    /// Runs the binary in the repository.
    fn run(&self, arguments: &[&str]) -> Fallible<Run> {
        Run::of(&mut self.shipnotes(arguments))
    }

    /// Runs the binary with JSON on stdout, and returns the notes.
    fn json(&self, arguments: &[&str]) -> Fallible<Value> {
        let run = self.run(&[&["--format=json", "-o", "-"], arguments].concat())?;
        assert_eq!(run.code, Some(0), "{}", run.stderr);
        Ok(serde_json::from_str(&run.stdout)?)
    }

    /// Runs git, and returns its trimmed output.
    fn git(&self, arguments: &[&str]) -> Fallible<String> {
        let run = Run::of(self.command("git").args(arguments))?;
        assert_eq!(run.code, Some(0), "git {arguments:?}: {}", run.stderr);
        Ok(run.stdout.trim().to_owned())
    }

    /// Makes a commit without files.
    fn commit(&self, message: &str) -> Fallible {
        self.git(&["commit", "--quiet", "--allow-empty", "-m", message])?;
        Ok(())
    }

    /// Writes a file in the repository.
    fn write(&self, name: &str, text: &str) -> Fallible {
        Ok(fs::write(self.repo.join(name), text)?)
    }

    /// Reads a file in the repository.
    fn read(&self, name: &str) -> Fallible<String> {
        let path = self.repo.join(name);
        fs::read_to_string(&path).map_err(|error| format!("{}: {error}", path.display()).into())
    }

    /// Checks that a run fails with `message` and writes no notes.
    fn assert_fails(&self, arguments: &[&str], message: &str) -> Fallible {
        let run = self.run(arguments)?;
        assert_eq!(run.code, Some(1), "{arguments:?}: {}", run.stderr);
        assert!(run.stderr.contains(message), "{arguments:?}: {}", run.stderr);
        assert_eq!(run.stdout, "");
        assert!(!self.repo.join("SHIPNOTES.md").exists(), "{arguments:?} wrote notes");
        Ok(())
    }
}

/// What a finished process left behind.
struct Run {
    /// The exit code. A process that a signal ended has none.
    code: Option<i32>,
    /// Everything on stdout.
    stdout: String,
    /// Everything on stderr.
    stderr: String,
}

impl Run {
    /// Runs `command` to its end.
    fn of(command: &mut Command) -> Fallible<Self> {
        Running::start(command)?.finish()
    }
}

/// A started process. Dropping it kills the process, so a test that fails leaves nothing behind.
struct Running(Child);

impl Running {
    /// Starts `command` without input, and captures its output.
    fn start(command: &mut Command) -> Fallible<Self> {
        Self::start_with(command, Stdio::null())
    }

    /// Starts `command` with `input`, and captures its output.
    fn start_with(command: &mut Command, input: impl Into<Stdio>) -> Fallible<Self> {
        command.stdin(input).stdout(Stdio::piped()).stderr(Stdio::piped());
        Ok(Self(command.spawn()?))
    }

    /// Waits for the end of the process, and fails after [`LIMIT`].
    fn finish(mut self) -> Fallible<Run> {
        let stdout = self.0.stdout.take().map(read_to_end);
        let stderr = self.0.stderr.take().map(read_to_end);
        wait_until("the process ends", || Ok(self.0.try_wait()?.is_some()))?;
        Ok(Run {
            code: self.0.wait()?.code(),
            stdout: stdout.map_or_else(|| Ok(String::new()), joined)?,
            stderr: stderr.map_or_else(|| Ok(String::new()), joined)?,
        })
    }
}

impl Drop for Running {
    fn drop(&mut self) {
        let ended = self.0.kill().and_then(|()| self.0.wait());
        assert!(
            ended.is_ok() || thread::panicking(),
            "could not end the process: {ended:?}"
        );
    }
}

/// Reads `source` on its own thread, because a process waits while a pipe is full.
fn read_to_end(mut source: impl Read + Send + 'static) -> JoinHandle<io::Result<String>> {
    thread::spawn(move || {
        let mut text = String::new();
        source.read_to_string(&mut text).map(|_| text)
    })
}

/// Returns the result of a thread that reads.
fn joined<T>(reader: JoinHandle<io::Result<T>>) -> Fallible<T> {
    Ok(reader.join().map_err(|_| "the reader panicked")??)
}

/// Calls `check` until it is true, and fails after [`LIMIT`].
fn wait_until(what: &str, mut check: impl FnMut() -> Fallible<bool>) -> Fallible {
    let start = Instant::now();
    while !check()? {
        if start.elapsed() > LIMIT {
            return Err(format!("waited too long until {what}").into());
        }
        thread::sleep(Duration::from_millis(5));
    }
    Ok(())
}

/// Returns the topics of the commits in the JSON notes, oldest first.
fn topics(notes: &Value) -> Vec<&str> {
    let hashes = notes["commits_order"].as_array().into_iter().flatten();
    hashes
        .filter_map(|hash| notes["commits"][hash.as_str()?]["topic"].as_str())
        .collect()
}

#[test]
fn a_run_without_arguments_writes_markdown_and_tells_what_it_chose() -> Fallible {
    let fixture = Fixture::new()?;
    fixture.git(&["remote", "set-head", "origin", "main"])?;

    let run = fixture.run(&[])?;

    let expected = format!(
        "🚀 Release Notes Generator\n\
        ━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━\n\
        ⚠️  No GitHub repository in github.repo or the git remote: the notes have no links to commits and pull \
        requests.\n\
        Reading already released work from origin/main, the default branch. Set git.shipped_ref to change it.\n\
        Starting after the last release tag, v1.0.0.\n\
        \n\
        ✨ Generated release notes for 3 commits\n\
        📄 Written to: {}\n",
        fixture.repo.join("SHIPNOTES.md").display()
    );
    assert_eq!(run.stderr, expected);
    assert_eq!(run.stdout, "", "stdout is for the notes only");
    assert_eq!(run.code, Some(0));
    let hash = |name| fixture.git(&["rev-parse", "--short=7", name]);
    let expected = format!(
        "## Changelog\n\n### Features\n\n- `{}` feat: a by `Test User`\n\n### Fixes\n\n- `{}` fix: b by `Test User`\n\n\
        ### Chores\n\n- `{}` chore: c by `Test User`\n",
        hash("HEAD~2")?,
        hash("HEAD~1")?,
        hash("HEAD")?
    );
    assert_eq!(fixture.read("SHIPNOTES.md")?, expected);
    Ok(())
}

#[test]
fn the_json_records_how_the_run_chose_its_inputs() -> Fallible {
    let fixture = Fixture::new()?;
    fixture.git(&["remote", "set-head", "origin", "main"])?;
    let (start, head) = (
        fixture.git(&["rev-parse", "v1.0.0"])?,
        fixture.git(&["rev-parse", "HEAD"])?,
    );

    let notes = fixture.json(&["--github.repo=acme/widgets"])?;

    assert_eq!(topics(&notes), ["feat: a", "fix: b", "chore: c"]);
    assert_eq!(notes["groups_order"], json!(["Features", "Fixes", "Chores"]));
    assert_eq!(notes["repository_url"], "https://github.com/acme/widgets");
    assert_eq!(notes["jira_url"], "");
    // The tests also run on the commit of a release, where the version has a tag.
    let version = env!("CARGO_PKG_VERSION");
    let git_ref = if version.ends_with("-dev") {
        "master".to_owned()
    } else {
        format!("v{version}")
    };
    assert_eq!(
        notes["$schema"],
        format!(
            "https://raw.githubusercontent.com/alexander-danilenko/shipnotes/{git_ref}/schema/\
            shipnotes-output.schema.json"
        )
    );
    let range_end = json!({ "ref": "HEAD", "hash": head });
    assert_eq!(
        notes["run"],
        json!({
            "range_start": { "ref": "v1.0.0", "hash": start, "source": "newest_tag" },
            "range_end": range_end,
            "shipped_ref": { "ref": "origin/main", "source": "default_branch" },
            "remote": "",
            "jira_filter_jql": "",
            "jira_filter_url": "",
        })
    );

    let explicit = ["HEAD~1", "--git.shipped_ref=origin/main", "--git.last_ref=HEAD~2"];
    let notes = fixture.json(&[&explicit[..], &["--git.remote=origin"]].concat())?;
    let parent = fixture.git(&["rev-parse", "HEAD~1"])?;
    assert_eq!(topics(&notes), ["chore: c"]);
    assert_eq!(
        notes["run"],
        json!({
            "range_start": { "ref": "HEAD~1", "hash": parent, "source": "argument" },
            "range_end": range_end,
            "shipped_ref": { "ref": "origin/main", "source": "config" },
            "remote": "origin",
            "jira_filter_jql": "",
            "jira_filter_url": "",
        })
    );

    fixture.git(&["remote", "set-head", "origin", "--delete"])?;
    // A URL can have a password in it, so it stays out of the notes.
    let notes = fixture.json(&[
        "--git.last_ref=HEAD~2",
        "--git.remote=https://me:secret@example.com/r.git",
    ])?;
    assert_eq!(topics(&notes), ["fix: b", "chore: c"]);
    assert_eq!(notes["run"]["range_start"]["source"], "last_ref");
    assert_eq!(notes["run"]["remote"], "");
    assert_eq!(notes["run"]["shipped_ref"], json!({ "ref": "", "source": "none" }));
    Ok(())
}

#[test]
fn dash_as_output_writes_the_same_bytes_to_stdout_and_no_file() -> Fallible {
    let fixture = Fixture::new()?;

    let run = fixture.run(&["-o", "-"])?;

    assert_eq!(run.code, Some(0), "{}", run.stderr);
    assert!(run.stderr.ends_with("Written to: stdout\n"), "{}", run.stderr);
    assert!(!fixture.repo.join("-").exists());
    assert!(!fixture.repo.join("SHIPNOTES.md").exists());
    fixture.run(&["-o", "file.md"])?;
    assert_eq!(fixture.read("file.md")?, run.stdout);
    Ok(())
}

#[test]
fn a_failed_gate_exits_with_2_after_the_notes_are_written() -> Fallible {
    let fixture = Fixture::new()?;
    let routing = r#"--routing=[{"subject":"/^fix/","actions":[{"fail":"needs a ticket"},{"add_group":"Fixes"}]}]"#;

    let run = fixture.run(&[routing, r#"--fail_on=["ungrouped"]"#])?;

    assert_eq!(run.code, Some(2), "{}", run.stderr);
    let hash = |name| fixture.git(&["rev-parse", "--short=7", name]);
    let expected = format!(
        "\n🚫 Release gate failed (3)\n   needs a ticket: {} fix: b\n   commit is in no group: {} feat: a\n   \
        commit is in no group: {} chore: c\n",
        hash("HEAD~1")?,
        hash("HEAD~2")?,
        hash("HEAD")?
    );
    assert!(run.stderr.ends_with(&expected), "{}", run.stderr);
    assert!(fixture.read("SHIPNOTES.md")?.contains("### Ungrouped"));

    assert_eq!(fixture.run(&["--routing=[]"])?.code, Some(0));
    Ok(())
}

#[test]
fn a_failed_gate_keeps_stdout_for_the_notes_and_shows_the_skipped_commit_that_failed() -> Fallible {
    let fixture = Fixture::new()?;
    let routing = r#"--routing=[
        {"subject":"/^fix/","actions":[{"fail":"not ready"},"skip"]},
        {"subject":"/^chore/","actions":["skip"]},
        {"subject":"/^feat/","actions":[{"add_group":"Features"}]}
    ]"#;

    let run = fixture.run(&[routing, "--format=json", "-o", "-"])?;

    assert_eq!(run.code, Some(2), "{}", run.stderr);
    let notes: Value = serde_json::from_str(&run.stdout)?;
    assert_eq!(topics(&notes), ["feat: a", "fix: b"]);
    let hash = fixture.git(&["rev-parse", "HEAD~1"])?;
    assert_eq!(notes["ungrouped"], json!([hash]));
    assert_eq!(
        notes["gate_failures"],
        json!([{ "check": "rule", "reason": "not ready", "commit": hash, "ticket": "" }])
    );
    let expected = format!("\n🚫 Release gate failed (1)\n   not ready: {hash:.7} fix: b\n");
    assert!(run.stderr.ends_with(&expected), "{}", run.stderr);

    let run = fixture.run(&[routing])?;
    assert_eq!(run.code, Some(2), "{}", run.stderr);
    let markdown = fixture.read("SHIPNOTES.md")?;
    assert!(
        markdown.contains("fix: b") && !markdown.contains("chore: c"),
        "{markdown}"
    );

    // Exit code 2 promises written notes, so a failed write is exit code 1.
    fs::create_dir(fixture.repo.join("folder"))?;
    let run = fixture.run(&[routing, "-o", "folder"])?;
    assert_eq!(run.code, Some(1), "{}", run.stderr);
    assert!(!run.stderr.contains("Release gate"), "{}", run.stderr);
    Ok(())
}

#[test]
fn a_variable_or_a_flag_turns_the_run_wide_checks_on_and_off() -> Fallible {
    let fixture = Fixture::new()?;
    fixture.commit("docs: d")?;
    let code = |file: &str, variable: Option<&str>, arguments: &[&str]| -> Fallible<Option<i32>> {
        fixture.write(".shipnotes.toml", &format!("{file}{CONFIG}"))?;
        let mut command = fixture.shipnotes(arguments);
        command.envs(variable.map(|value| ("SHIPNOTES_FAIL_ON", value)));
        Ok(Run::of(&mut command)?.code)
    };
    let (on, off) = (r#"["ungrouped"]"#, "[]");
    let in_file = format!("fail_on = {on}\n");

    assert_eq!(code("", None, &[])?, Some(0), "no check is on by default");
    assert_eq!(code(&in_file, None, &[])?, Some(2));
    assert_eq!(code(&in_file, None, &["--fail_on=[]"])?, Some(0));
    assert_eq!(code(&in_file, Some(off), &[])?, Some(0));
    assert_eq!(code("", Some(on), &[])?, Some(2));
    assert_eq!(code("", Some(on), &["--fail_on=[]"])?, Some(0));
    Ok(())
}

#[test]
fn the_template_of_the_config_shapes_the_markdown() -> Fallible {
    let fixture = Fixture::new()?;
    let template = |text: &str| format!("--markdown.template={text}");

    let run = fixture.run(&["-o", "-", &template("{{ commits_order | length }} commits")])?;
    assert_eq!(run.stdout, "3 commits");

    // The JSON output does not use the template, so a wrong one does not stop it.
    assert_eq!(topics(&fixture.json(&[&template("{{ no_such_key }}")])?).len(), 3);

    // The cause is there once.
    let run = fixture.run(&[&template("{{ no_such_key }}")])?;
    assert_eq!(run.code, Some(1));
    let message = "💥 could not write the notes with markdown.template: template line 1: undefined value: \
        `no_such_key` is undefined";
    assert_eq!(run.stderr.lines().last(), Some(message));
    Ok(())
}

#[test]
fn without_a_config_file_the_notes_are_one_list() -> Fallible {
    let fixture = Fixture::new()?;
    fs::remove_file(fixture.repo.join(".shipnotes.toml"))?;

    let run = fixture.run(&["-o", "-"])?;

    assert!(run.stderr.contains("No .shipnotes.toml found"), "{}", run.stderr);
    assert!(!run.stdout.contains("###"), "{}", run.stdout);
    assert_eq!(run.stdout.matches("\n- ").count(), 3);
    Ok(())
}

#[test]
fn variables_and_flags_change_the_config_and_a_flag_wins() -> Fallible {
    let fixture = Fixture::new()?;
    let mut command = fixture.shipnotes(&["-o", "-", "--git.last_ref=HEAD~1"]);
    command.envs([
        ("SHIPNOTES_GIT_LAST_REF", "HEAD~2"),
        ("SHIPNOTES_MARKDOWN_TEMPLATE", "{{ run.range_start.ref }}"),
    ]);
    assert_eq!(Run::of(&mut command)?.stdout, "HEAD~1");
    Ok(())
}

#[test]
fn a_token_in_the_committed_config_gets_a_warning() -> Fallible {
    let fixture = Fixture::new()?;
    fixture.write(".shipnotes.toml", "[jira]\ntoken = \"secret-token\"\n")?;
    let run = fixture.run(&[])?;
    assert!(run.stderr.contains("jira.token is a plain value"), "{}", run.stderr);
    assert!(!run.stderr.contains("secret-token"));
    Ok(())
}

#[test]
fn a_repository_that_is_not_on_github_gets_a_warning() -> Fallible {
    let fixture = Fixture::new()?;
    let run = fixture.run(&["--github.repo=https://gitlab.com/acme/widgets"])?;
    assert_eq!(run.code, Some(0));
    let warning = "⚠️  https://gitlab.com/acme/widgets is not on github.com";
    assert!(run.stderr.contains(warning), "{}", run.stderr);

    let run = fixture.run(&["--github.repo=acme/widgets", "--git.shipped_ref=main"])?;
    assert!(!run.stderr.contains("⚠️"), "{}", run.stderr);
    assert!(run.stderr.contains("Reading already released work from main.\n"));
    Ok(())
}

#[test]
fn github_links_point_at_the_pull_requests_that_exist() -> Fallible {
    let fixture = Fixture::new()?;
    fixture.commit("feat: d (#1) (#2)")?;
    fixture.git(&["push", "--quiet", "origin", "HEAD:refs/pull/1/head"])?;
    // Git reads the local remote in the place of GitHub.
    let stand_in = |path: &str| {
        let key = format!("url.{path}.insteadOf");
        fixture.git(&["config", &key, "https://github.com/acme/widgets"])?;
        Fallible::Ok(key)
    };
    let key = stand_in("../remote.git")?;
    let arguments = ["--github.repo=acme/widgets", GITHUB_LINKS];

    let plain = fixture.json(&arguments[..1])?;
    assert_eq!(topics(&plain).last(), Some(&"feat: d (#1) (#2)"), "the links are off");
    let notes = fixture.json(&arguments)?;
    let expected = "feat: d [(#1)](https://github.com/acme/widgets/pull/1) (#2)";
    assert_eq!(topics(&notes), ["feat: a", "fix: b", "chore: c", expected]);

    // Without an answer the run stops, because the notes would miss links in silence.
    fixture.git(&["config", "--unset", &key])?;
    stand_in("../no-such-remote.git")?;
    fixture.assert_fails(&arguments, "git ls-remote failed")?;
    // A range without a pull request needs no answer.
    fixture.commit("feat: e")?;
    assert_eq!(
        topics(&fixture.json(&[&arguments[..], &["HEAD~1"]].concat())?),
        ["feat: e"]
    );
    Ok(())
}

#[test]
fn github_links_point_at_the_commits_that_the_remote_has() -> Fallible {
    let fixture = Fixture::new()?;
    let pushed = fixture.git(&["rev-parse", "v1.0.0"])?;
    let short = fixture.git(&["rev-parse", "--short=9", "v1.0.0"])?;
    let not_pushed = fixture.git(&["rev-parse", "HEAD"])?;
    fixture.commit(&format!("fix: undo {short} and {not_pushed}"))?;
    // This run needs no network: it has no pull request to look up, and a ref instead of a release tag.
    fixture.git(&["remote", "set-url", "origin", "https://github.com/acme/widgets.git"])?;

    let notes = fixture.json(&["HEAD~1", GITHUB_LINKS])?;

    let link = format!("[{short}](https://github.com/acme/widgets/commit/{pushed})");
    assert_eq!(topics(&notes), [format!("fix: undo {link} and {not_pushed}")]);
    Ok(())
}

#[test]
fn a_wrong_input_stops_the_run_with_its_reason() -> Fallible {
    let fixture = Fixture::new()?;
    let cases: [(&[&str], &str); 11] = [
        (&["--jql=x"], "unexpected argument '--jql'"),
        (
            &["--jira.filter.jql", "x"],
            "'--jira.filter.jql' needs its value after '='",
        ),
        (&["--jira.nope=1"], "flag --jira.nope=: jira.nope: unknown key"),
        (&["no-such-branch"], "could not find the commit \"no-such-branch\""),
        (&["--", "--upload-pack=x"], "invalid range start"),
        (&["--github.repo=nothing"], "could not use github.repo: write a URL"),
        (
            &["--git.shipped_ref=-x"],
            "could not use git.shipped_ref: write the name",
        ),
        (&["init", "default"], "[possible values: conventional, "),
        (
            &[r#"--routing=[{"ticket_title":"/x/","actions":["skip"]}]"#],
            "routing[0].ticket_title: needs Jira. Set jira.enabled to true",
        ),
        (
            &[GITHUB_LINKS],
            "github_markdown_links needs a repository on github.com, but github.repo and the git remote name none",
        ),
        (
            &[GITHUB_LINKS, "--github.repo=https://gitlab.com/acme/widgets"],
            "needs a repository on github.com, but https://gitlab.com/acme/widgets is not",
        ),
    ];
    for (arguments, message) in cases {
        fixture.assert_fails(arguments, message)?;
    }

    // A notice before the error stays, and there is no release to start after.
    fixture.git(&["remote", "remove", "origin"])?;
    for (arguments, error) in [
        (&["--git.shipped_ref=-x"][..], "💥 could not use git.shipped_ref: "),
        (&[], "💥 no release tag on the remote is reachable from HEAD"),
    ] {
        let run = fixture.run(arguments)?;
        assert_eq!(run.code, Some(1), "{}", run.stderr);
        assert!(run.stderr.contains("⚠️  No GitHub repository"), "{}", run.stderr);
        assert!(run.stderr.contains(error), "{}", run.stderr);
    }

    // The message of a missing program has the cause.
    let run = Run::of(fixture.shipnotes(&["HEAD~1"]).env("PATH", ""))?;
    assert_eq!(run.code, Some(1));
    assert!(run.stderr.contains("could not run git"), "{}", run.stderr);
    assert!(run.stderr.contains("No such file or directory"), "{}", run.stderr);

    fs::rename(
        fixture.repo.join(".shipnotes.toml"),
        fixture.repo.join(".shipnotes.yml"),
    )?;
    fixture.assert_fails(&[], "is a config of shipnotes 1")
}

#[test]
fn a_folder_outside_a_repository_is_an_error_of_git() -> Fallible {
    let fixture = Fixture::new()?;
    fs::create_dir(fixture.root.path().join("empty"))?;
    fixture.assert_fails(&["HEAD~1", "--repo-dir", "../empty"], "not a git repository")
}

#[test]
fn version_and_help_go_to_stdout() -> Fallible {
    let fixture = Fixture::new()?;
    for arguments in [
        &["-v"][..],
        &["--version"],
        &["render", "--version"],
        &["render", "n.json", "-v"],
        &["init", "--version"],
    ] {
        let run = fixture.run(arguments)?;
        assert_eq!((run.code, run.stderr.as_str()), (Some(0), ""));
        assert_eq!(run.stdout, format!("shipnotes {}\n", env!("CARGO_PKG_VERSION")));
    }
    for flag in ["-h", "--help"] {
        let run = fixture.run(&[flag])?;
        assert_eq!((run.code, run.stderr.as_str()), (Some(0), ""));
        assert!(run.stdout.contains("Usage: shipnotes [REF]"), "{}", run.stdout);
        assert!(run.stdout.contains("Exit codes:"), "{}", run.stdout);
    }
    Ok(())
}

#[test]
fn the_repository_is_the_flag_then_the_variable_then_the_one_around_the_current_folder() -> Fallible {
    let fixture = Fixture::new()?;
    let nested = fixture.repo.join("a/b");
    fs::create_dir_all(&nested)?;
    let written_to = |arguments: &[&str], current: &Path, variable: &str| -> Fallible<String> {
        // Without the shell of `shipnotes`, which corrects `PWD`.
        let mut command = fixture.command(env!("CARGO_BIN_EXE_shipnotes"));
        command.arg("HEAD~1").args(arguments);
        command.current_dir(current).env("SHIPNOTES_REPO_DIR", variable);
        // Programs that start another one in a folder do not always update this variable.
        command.env("PWD", env::temp_dir());
        let run = Run::of(&mut command)?;
        let path = run.stderr.trim_end().rsplit_once("Written to: ");
        Ok(path.ok_or_else(|| run.stderr.clone())?.1.to_owned())
    };
    let in_dir = |dir: &Path| dir.join("SHIPNOTES.md").display().to_string();
    let nested_text = nested.display().to_string();

    assert_eq!(written_to(&[], &nested, "")?, in_dir(&fixture.repo));
    assert_eq!(written_to(&[], &fixture.repo, &nested_text)?, in_dir(&nested));
    assert_eq!(
        written_to(&["--repo-dir", "a"], &fixture.repo, &nested_text)?,
        in_dir(&fixture.repo.join("a"))
    );
    Ok(())
}

#[test]
fn a_folder_without_a_repository_around_it_is_used_as_it_is() -> Fallible {
    let fixture = Fixture::new()?;
    let outside = fixture.root.path().join("outside");
    fs::create_dir(&outside)?;
    let run = Run::of(fixture.shipnotes(&["init", "conventional"]).current_dir(&outside))?;
    assert_eq!(run.code, Some(0), "{}", run.stderr);
    assert!(outside.join(".shipnotes.toml").exists());
    Ok(())
}

#[test]
fn an_absolute_path_does_not_start_at_the_repository() -> Fallible {
    let fixture = Fixture::new()?;
    let path = |name: &str| fixture.root.path().join(name).display().to_string();
    let (notes, template, output) = (path("notes.json"), path("count.jinja"), path("new/notes.md"));
    fs::write(&template, "{{ commits_order | length }} commits")?;

    let run = fixture.run(&["--format=json", "-o", &notes])?;
    assert_eq!(run.code, Some(0), "{}", run.stderr);
    let run = fixture.run(&["render", &notes, "--template", &template, "-o", &output])?;

    assert_eq!(run.code, Some(0), "{}", run.stderr);
    assert_eq!(fs::read_to_string(output)?, "3 commits");
    Ok(())
}

#[test]
fn a_relative_output_starts_at_the_repository_and_gets_its_folders() -> Fallible {
    let fixture = Fixture::new()?;
    let repo = fixture.repo.display().to_string();
    let mut command = fixture.shipnotes(&["--repo-dir", &repo, "-o", "docs/new/notes.md"]);
    let run = Run::of(command.current_dir(fixture.root.path()))?;
    assert_eq!(run.code, Some(0), "{}", run.stderr);
    assert!(fixture.read("docs/new/notes.md")?.starts_with("## Changelog"));

    // A name can start with a dash.
    assert_eq!(fixture.run(&["-o", "-notes.md"])?.code, Some(0));
    assert!(fixture.read("-notes.md")?.starts_with("## Changelog"));

    // A folder is in the place of the file.
    fixture.assert_fails(&["-o", "docs"], "could not write ")?;
    // A file is in the place of the folder.
    fixture.assert_fails(&["-o", ".shipnotes.toml/notes.md"], "could not write ")
}

#[test]
fn saved_json_renders_to_the_same_markdown_as_the_run() -> Fallible {
    let fixture = Fixture::new()?;
    let options = ["--github.repo=acme/widgets", r#"--fail_on=["ungrouped"]"#];
    let markdown = fixture.run(&[&options[..], &["-o", "-"]].concat())?.stdout;
    assert_eq!(fixture.run(&[&options[..], &["--format=json"]].concat())?.code, Some(0));

    // Outside a repository of git, and without the program: the paths still start at the folder of the notes.
    fs::remove_dir_all(fixture.repo.join(".git"))?;
    let repo = fixture.repo.display().to_string();
    let mut command = fixture.shipnotes(&["render", "SHIPNOTES.json", "--repo-dir", &repo]);
    let run = Run::of(command.current_dir(fixture.root.path()).env("PATH", ""))?;

    let expected = format!(
        "🚀 Release Notes Generator\n\
        ━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━\n\
        \n\
        ✨ Rendered release notes\n\
        📄 Written to: {}\n",
        fixture.repo.join("SHIPNOTES.md").display()
    );
    assert_eq!((run.code, run.stdout.as_str()), (Some(0), ""), "{}", run.stderr);
    assert_eq!(run.stderr, expected);
    assert_eq!(fixture.read("SHIPNOTES.md")?, markdown);

    let input = fs::File::open(fixture.repo.join("SHIPNOTES.json"))?;
    let run = Running::start_with(&mut fixture.shipnotes(&["render", "-", "-o", "-"]), input)?.finish()?;
    assert_eq!((run.code, run.stdout), (Some(0), markdown), "{}", run.stderr);
    Ok(())
}

#[test]
fn a_failed_gate_in_saved_notes_does_not_change_the_exit_code() -> Fallible {
    let fixture = Fixture::new()?;
    let gate = ["--routing=[]", r#"--fail_on=["ungrouped"]"#, "--format=json"];
    assert_eq!(fixture.run(&gate)?.code, Some(2));
    assert_eq!(fixture.run(&["render", "SHIPNOTES.json"])?.code, Some(0));
    Ok(())
}

#[test]
fn render_takes_the_template_from_the_flag_then_the_config_then_the_default() -> Fallible {
    let fixture = Fixture::new()?;
    fixture.write("notes.json", r#"{ "generated_at": "2026-12-08T10:30:00+02:00" }"#)?;
    let render = |arguments: &[&str]| fixture.run(&[&["render", "notes.json", "-o", "-"], arguments].concat());

    fs::remove_file(fixture.repo.join(".shipnotes.toml"))?;
    let run = render(&[])?;
    assert_eq!(run.stdout, "## Changelog\n");
    assert!(run.stderr.contains("No .shipnotes.toml found"), "{}", run.stderr);

    fixture.write(".shipnotes.toml", "[markdown]\ntemplate = \"from the config\"\n")?;
    assert_eq!(render(&[])?.stdout, "from the config");
    assert_eq!(render(&["--markdown.template=from a flag"])?.stdout, "from a flag");

    fixture.write("new.jinja", "{{ generated_at }}\n")?;
    let run = render(&["--template", "new.jinja"])?;
    assert_eq!(run.stdout, "2026-12-08T10:30:00+02:00\n");
    let mut command = fixture.shipnotes(&["render", "notes.json", "-o", "-", "--template", "-"]);
    let input = fs::File::open(fixture.repo.join("new.jinja"))?;
    assert_eq!(Running::start_with(&mut command, input)?.finish()?.stdout, run.stdout);
    Ok(())
}

#[test]
fn an_error_of_render_names_the_input_that_is_wrong() -> Fallible {
    let fixture = Fixture::new()?;
    fixture.write("good.json", "{}")?;
    fixture.write("extra.json", r#"{ "run": { "summary": "added with jq" } }"#)?;
    fixture.write("future.json", r#"{ "$schema": "https://x/v3.0.0/s.json" }"#)?;
    fixture.write("empty.jinja", "")?;
    fixture.write("typo.jinja", "\n{{ comits }}")?;
    fixture.write("go.jinja", "{{ .commits }}")?;
    fixture.write("binary", "")?;
    fs::write(fixture.repo.join("binary"), [0xff])?;
    let path = |name: &str| fixture.repo.join(name).display().to_string();
    let jira = [
        "--jira.enabled=true",
        "--jira.base_url=https://acme.atlassian.net",
        "--jira.commit_subject_regex=/[A-Z]+-[0-9]+/",
    ];
    let cases = [
        (&["gone.json"][..], format!("could not read {}: ", path("gone.json"))),
        (&["binary"], format!("could not read {}: ", path("binary"))),
        (
            &["extra.json"],
            format!(
                "could not use {}: not a JSON document of shipnotes: run: unknown field `summary`",
                path("extra.json")
            ),
        ),
        (
            &["future.json"],
            format!("could not use {}: shipnotes 3 wrote it", path("future.json")),
        ),
        // Without input, stdin is empty.
        (&["-"], "could not use stdin: not a JSON document".to_owned()),
        (
            &["good.json", "--template", "empty.jinja"],
            format!("the template {} is empty", path("empty.jinja")),
        ),
        (
            &["good.json", "--template", "gone.jinja"],
            format!("could not read {}: ", path("gone.jinja")),
        ),
        (
            &["good.json", "--template", "typo.jinja"],
            format!("with the template {}: template line 2: ", path("typo.jinja")),
        ),
        (
            &["good.json", "--template", "go.jinja"],
            "This looks like a Go template".to_owned(),
        ),
        (
            &["good.json", "--markdown.template={{ comits }}"],
            "with markdown.template: template line 1: ".to_owned(),
        ),
        // Render never calls Jira, but it checks the config as a run does.
        (&["good.json", jira[0], jira[1], jira[2]], "jira.token".to_owned()),
    ];
    for (arguments, message) in cases {
        fixture.assert_fails(&[&["render"], arguments].concat(), &message)?;
    }
    Ok(())
}

#[test]
fn render_with_jira_on_calls_no_jira() -> Fallible {
    let fixture = Fixture::new()?;
    fixture.write("notes.json", "{}")?;
    let run = fixture.run(&[
        "render",
        "notes.json",
        "--jira.enabled=true",
        // Nothing listens there.
        "--jira.base_url=http://127.0.0.1:1",
        "--jira.commit_subject_regex=/[A-Z]+-[0-9]+/",
        "--jira.email=a@example.com",
        "--jira.token=t",
    ])?;
    assert_eq!(run.code, Some(0), "{}", run.stderr);
    Ok(())
}

#[cfg(unix)]
mod unix {
    //! Tests that need links, permissions, scripts or signals.

    use std::fs::OpenOptions;
    use std::os::unix::fs::{PermissionsExt, symlink};

    use super::*;

    /// Returns the permissions of a file.
    fn mode(path: &Path) -> Fallible<u32> {
        Ok(fs::metadata(path)?.permissions().mode() & 0o777)
    }

    /// Sends a signal such as `-TERM` to a process, and tells whether it exists.
    fn send(signal: &str, process: &str) -> Fallible<bool> {
        let status = Command::new("kill")
            .args([signal, process])
            .stderr(Stdio::null())
            .status()?;
        Ok(status.success())
    }

    /// Sends a signal to a run.
    pub(super) fn signal(run: &Running, signal: &str) -> Fallible {
        assert!(send(signal, &run.0.id().to_string())?, "{signal}");
        Ok(())
    }

    /// Makes the notes longer than a pipe can hold.
    fn commit_long_message(fixture: &Fixture) -> Fallible {
        fixture.write("message", &format!("feat: long\n\n{}", "long text\n".repeat(50_000)))?;
        fixture.git(&["commit", "--quiet", "--allow-empty", "-F", "message"])?;
        Ok(())
    }

    /// Reads the first byte, and returns the pipe. After it, a run with long notes waits for its reader.
    fn read_first_byte<R: Read + Send + 'static>(mut pipe: R) -> Fallible<R> {
        let reader = thread::spawn(move || pipe.read_exact(&mut [0]).map(|()| pipe));
        wait_until("the run writes", || Ok(reader.is_finished()))?;
        joined(reader)
    }

    /// Prepares a run with `script` in the place of git. The script writes its process id to the returned file.
    fn with_fake_git(fixture: &Fixture, script: &str, arguments: &[&str]) -> Fallible<(Command, PathBuf)> {
        let tools = fixture.root.path().join("tools");
        let started = fixture.root.path().join("started");
        fs::create_dir_all(&tools)?;
        fs::write(tools.join("git"), format!("#!/bin/sh\n{script}\n"))?;
        fs::set_permissions(tools.join("git"), fs::Permissions::from_mode(0o755))?;
        let path = env::var("PATH")?;
        let mut command = fixture.shipnotes(arguments);
        command.env("PATH", format!("{}:{path}", tools.display()));
        command.env("REAL_PATH", path).env("STARTED", &started);
        Ok((command, started))
    }

    /// Waits for the script of [`with_fake_git`], and returns its process id.
    fn process_id(started: &Path) -> Fallible<String> {
        wait_until("git starts", || {
            Ok(fs::read_to_string(started).is_ok_and(|text| text.ends_with('\n')))
        })?;
        let id = fs::read_to_string(started)?.trim().to_owned();
        fs::remove_file(started)?;
        Ok(id)
    }

    #[test]
    fn a_new_file_has_fixed_permissions_and_an_old_one_keeps_its_own() -> Fallible {
        let fixture = Fixture::new()?;
        let script = format!("umask 0; '{}' -o new/notes.md", env!("CARGO_BIN_EXE_shipnotes"));
        assert_eq!(Run::of(fixture.command("sh").args(["-c", &script]))?.code, Some(0));
        assert_eq!(mode(&fixture.repo.join("new"))?, 0o750);
        assert_eq!(mode(&fixture.repo.join("new/notes.md"))?, 0o644);

        fixture.write("old.md", &"old text\n".repeat(1_000))?;
        fs::set_permissions(fixture.repo.join("old.md"), fs::Permissions::from_mode(0o600))?;
        symlink("old.md", fixture.repo.join("link.md"))?;
        assert_eq!(fixture.run(&["-o", "link.md"])?.code, Some(0));
        assert!(fs::symlink_metadata(fixture.repo.join("link.md"))?.is_symlink());
        assert_eq!(fixture.read("old.md")?, fixture.read("new/notes.md")?);
        assert_eq!(mode(&fixture.repo.join("old.md"))?, 0o600);
        Ok(())
    }

    #[test]
    fn the_message_has_the_real_path_of_the_file() -> Fallible {
        let fixture = Fixture::new()?;
        fs::create_dir(fixture.repo.join("real"))?;
        symlink("real", fixture.repo.join("link"))?;
        let run = fixture.run(&["-o", "link/../link/notes.md"])?;
        let written_to = format!("Written to: {}\n", fixture.repo.join("real/notes.md").display());
        assert!(run.stderr.ends_with(&written_to), "{}", run.stderr);
        Ok(())
    }

    #[test]
    fn a_reader_that_stops_early_is_no_error() -> Fallible {
        let fixture = Fixture::new()?;
        commit_long_message(&fixture)?;
        let mut run = Running::start(&mut fixture.shipnotes(&["--format=json", "-o", "-"]))?;
        drop(read_first_byte(run.0.stdout.take().ok_or("no stdout")?)?);
        let run = run.finish()?;
        assert_eq!(run.code, Some(0), "{}", run.stderr);
        assert!(run.stderr.ends_with("Written to: stdout\n"), "{}", run.stderr);
        Ok(())
    }

    #[test]
    fn a_signal_stops_a_run_that_waits_for_its_reader() -> Fallible {
        let fixture = Fixture::new()?;
        commit_long_message(&fixture)?;
        let mut run = Running::start(&mut fixture.shipnotes(&["--format=json", "-o", "-"]))?;
        let unread = read_first_byte(run.0.stdout.take().ok_or("no stdout")?)?;
        signal(&run, "-INT")?;
        assert_eq!(run.finish()?.code, Some(1));
        drop(unread);

        // The output file can be a pipe too.
        Run::of(fixture.command("mkfifo").arg("pipe"))?;
        let run = Running::start(&mut fixture.shipnotes(&["--format=json", "-o", "pipe"]))?;
        // Also open for writing, because only then this does not wait for the run.
        let pipe = OpenOptions::new()
            .read(true)
            .write(true)
            .open(fixture.repo.join("pipe"))?;
        let unread = read_first_byte(pipe)?;
        signal(&run, "-TERM")?;
        assert_eq!(run.finish()?.code, Some(1));
        drop(unread);
        Ok(())
    }

    #[test]
    fn a_signal_stops_a_render_that_waits_for_its_input() -> Fallible {
        let fixture = Fixture::new()?;
        let mut run = Running::start_with(&mut fixture.shipnotes(&["render", "-"]), Stdio::piped())?;
        // The header comes before the wait.
        let unread = read_first_byte(run.0.stderr.take().ok_or("no stderr")?)?;
        thread::sleep(Duration::from_millis(50));
        signal(&run, "-INT")?;
        wait_until("the run ends", || Ok(run.0.try_wait()?.is_some()))?;
        assert_eq!(run.0.wait()?.code(), Some(1));
        drop(unread);
        assert!(!fixture.repo.join("SHIPNOTES.md").exists());
        Ok(())
    }

    #[test]
    fn a_signal_stops_the_run_and_its_git_process() -> Fallible {
        let fixture = Fixture::new()?;
        for name in ["-INT", "-TERM"] {
            let (mut command, started) = with_fake_git(&fixture, "echo $$ > \"$STARTED\"\nexec sleep 60", &[])?;
            let run = Running::start(&mut command)?;
            let git = process_id(&started)?;

            signal(&run, name)?;

            let run = run.finish()?;
            assert_eq!(run.code, Some(1), "{name}: {}", run.stderr);
            assert!(run.stderr.contains("💥 stopped by a signal"), "{}", run.stderr);
            wait_until("git is gone", || Ok(!send("-0", &git)?))?;
        }
        assert!(!fixture.repo.join("SHIPNOTES.md").exists());
        Ok(())
    }

    #[test]
    fn ctrl_c_that_also_ends_git_writes_no_notes() -> Fallible {
        let fixture = Fixture::new()?;
        // The run can go on without `git patch-id`, but not after Ctrl-C.
        let script = r#"[ "$1" = patch-id ] && echo $$ > "$STARTED" && exec sleep 60
PATH=$REAL_PATH exec git "$@""#;
        // The order of two events was random, so one try proves little.
        for _ in 0..5 {
            let (mut command, started) = with_fake_git(&fixture, script, &["-o", "-"])?;
            let run = Running::start(&mut command)?;
            let git = process_id(&started)?;

            // The pause makes both events ready at the same time.
            signal(&run, "-STOP")?;
            signal(&run, "-INT")?;
            assert!(send("-INT", &git)?);
            thread::sleep(Duration::from_millis(50));
            signal(&run, "-CONT")?;

            let run = run.finish()?;
            assert_eq!((run.code, run.stdout.as_str()), (Some(1), ""), "{}", run.stderr);
        }
        Ok(())
    }
}
