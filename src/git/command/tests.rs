use std::path::PathBuf;
use std::time::Duration;

use super::super::tests::TestRepository;
use super::*;

#[tokio::test]
async fn a_failed_command_reports_what_git_wrote_to_stderr() {
    let dir = tempfile::tempdir().unwrap();
    let error = output(git(dir.path(), &["rev-parse", "--git-dir"])).await.unwrap_err();
    let message = error.to_string();
    assert!(
        message.starts_with("git rev-parse failed: fatal: not a git repository"),
        "{message}"
    );
}

#[tokio::test]
async fn a_failed_command_without_a_message_reports_its_exit_status() {
    let repository = TestRepository::new();
    let quiet = git(repository.dir.path(), &["rev-parse", "--verify", "--quiet", "nope"]);
    let error = output(quiet).await.unwrap_err();
    assert_eq!(error.to_string(), "git rev-parse failed: exit status: 1");
}

#[tokio::test]
async fn a_program_that_cannot_start_is_named() {
    let missing = PathBuf::from("/no/such/folder");
    let error = output(git(&missing, &["log"])).await.unwrap_err();
    let cause = std::error::Error::source(&error).unwrap().to_string();
    let message = error.to_string();
    assert!(message.starts_with("could not run git: "), "{message}");
    assert!(
        !message.contains(&cause),
        "the chain of errors shows the cause: {message}"
    );
}

#[tokio::test]
async fn git_does_not_ask_for_a_password_in_the_terminal() {
    let dir = tempfile::tempdir().unwrap();
    let show = ["-c", "alias.show-prompt=!echo $GIT_TERMINAL_PROMPT", "show-prompt"];
    assert_eq!(output(git(dir.path(), &show)).await.unwrap(), "0\n");
}

#[test]
fn git_does_not_inherit_the_diff_options_of_the_environment() {
    let command = git(Path::new("."), &["log"]);
    let removed = (std::ffi::OsStr::new("GIT_DIFF_OPTS"), None);
    assert!(command.as_std().get_envs().any(|variable| variable == removed));
}

#[tokio::test]
async fn a_pipe_passes_more_data_than_its_buffer_holds() {
    let repository = TestRepository::new();
    let large = "line\n".repeat(200_000);
    repository.commit("large.txt", &large, "feat: large");
    let dir = repository.dir.path();
    let printed = pipe(
        git(dir, &["cat-file", "blob", "HEAD:large.txt"]),
        git(dir, &["hash-object", "--stdin"]),
    );
    assert_eq!(printed.await.unwrap().trim(), repository.hash_of("HEAD:large.txt"));
}

#[tokio::test]
async fn a_pipe_fails_when_either_side_fails() {
    let repository = TestRepository::new();
    let dir = repository.dir.path();
    for (producer, consumer) in [
        (["cat-file", "blob", "nope"], ["hash-object", "--stdin"]),
        (["config", "--list", "--local"], ["hash-object", "--nope"]),
    ] {
        assert!(pipe(git(dir, &producer), git(dir, &consumer)).await.is_err());
    }
}

/// Ctrl-C drops the future that waits for git.
#[tokio::test]
async fn a_process_ends_when_nobody_waits_for_it() {
    let dir = tempfile::tempdir().unwrap();
    let pid_file = dir.path().join("pid");
    let mut sleep = command("sh", &["-c", "echo $$ > pid.new && mv pid.new pid && exec sleep 60"]);
    sleep.current_dir(dir.path());
    let started = async {
        while !pid_file.exists() {
            tokio::time::sleep(Duration::from_millis(10)).await;
        }
    };
    tokio::select! {
        result = output(sleep) => panic!("the process ended too early: {result:?}"),
        () = started => {}
    }

    let pid = std::fs::read_to_string(&pid_file).unwrap();
    let is_running = || {
        let ps = std::process::Command::new("ps")
            .args(["-o", "stat=", "-p", pid.trim()])
            .output();
        let state = String::from_utf8(ps.unwrap().stdout).unwrap();
        !state.trim().is_empty() && !state.trim().starts_with('Z')
    };
    for _ in 0..500 {
        if !is_running() {
            return;
        }
        tokio::time::sleep(Duration::from_millis(10)).await;
    }
    panic!("the process {pid} still runs");
}

#[test]
fn each_byte_that_is_not_utf_8_becomes_one_replacement_character() {
    assert_eq!(text("naïve".as_bytes()), "naïve");
    assert_eq!(text(b"a\xe2\x82b\xff"), "a\u{fffd}\u{fffd}b\u{fffd}");
}
