//! Temporary repositories for the tests of this module, and the environment that keeps them away from the real ones.

use std::collections::BTreeMap;
use std::ffi::OsStr;
use std::process::Command;
use std::{env, fs};

use tempfile::TempDir;

use super::*;
use crate::commit::Commit;

/// Hides the git settings of the developer, and the repository of a git process around the tests such as a hook. Every
/// process that this module starts in a test goes through here.
pub(super) fn isolate(command: &mut Command) {
    for (name, _) in env::vars_os() {
        if name.as_encoded_bytes().starts_with(b"GIT_") {
            command.env_remove(name);
        }
    }
    command.envs([
        ("GIT_CONFIG_GLOBAL", "/dev/null"),
        // Git reads a global ignore file from here, also without a global config.
        ("XDG_CONFIG_HOME", "/dev/null"),
        ("GIT_CONFIG_NOSYSTEM", "1"),
        ("GIT_AUTHOR_NAME", "Test User"),
        ("GIT_AUTHOR_EMAIL", "test@example.com"),
        ("GIT_AUTHOR_DATE", "2024-01-15T10:30:00Z"),
        ("GIT_COMMITTER_NAME", "Test User"),
        ("GIT_COMMITTER_EMAIL", "test@example.com"),
        ("GIT_COMMITTER_DATE", "2024-01-15T10:30:00Z"),
    ]);
    command.env("GIT_CEILING_DIRECTORIES", env::temp_dir());
    if command.get_program() == "ssh" {
        command.args(["-F", concat!(env!("CARGO_MANIFEST_DIR"), "/testdata/ssh_config")]);
    }
}

/// A real repository in a temporary folder.
pub(super) struct TestRepository {
    /// The folder. Dropping it deletes the repository.
    pub(super) dir: TempDir,
}

impl TestRepository {
    /// Creates a repository on the branch `master`, without commits.
    pub(super) fn new() -> Self {
        Self::init(&["-b", "master"])
    }

    /// Creates a repository without files, to push to.
    pub(super) fn bare() -> Self {
        Self::init(&["--bare"])
    }

    /// Creates a repository with the extra `options` of `git init`.
    fn init(options: &[&str]) -> Self {
        let repository = Self {
            dir: TempDir::new().unwrap(),
        };
        repository.git(&[&["init", "--quiet"], options].concat());
        repository
    }

    /// Creates a repository that pushed two releases to `origin`: `v1.0.0`, and `v1.1.0` with an annotated tag. One
    /// more commit follows them. Keep the remote alive as long as the test needs it.
    pub(super) fn with_releases() -> (Self, Self) {
        let remote = Self::bare();
        let repository = Self::new();
        repository.git(&["remote", "add", "origin", &remote.path()]);
        repository.commit("a.txt", "a", "feat: a");
        repository.git(&["tag", "v1.0.0"]);
        repository.commit("b.txt", "b", "feat: b");
        repository.git(&["tag", "-a", "v1.1.0", "-m", "v1.1.0"]);
        repository.commit("c.txt", "c", "feat: c");
        repository.git(&["push", "--quiet", "origin", "master", "--tags"]);
        (repository, remote)
    }

    /// Returns the folder as text.
    pub(super) fn path(&self) -> String {
        self.dir.path().to_str().unwrap().to_owned()
    }

    /// Opens the repository with the code under test.
    pub(super) fn open(&self) -> Repository {
        Repository::new(self.dir.path())
    }

    /// Runs git and returns its trimmed output.
    pub(super) fn git(&self, arguments: &[&str]) -> String {
        let mut command = Command::new("git");
        isolate(&mut command);
        let output = command.args(arguments).current_dir(self.dir.path()).output().unwrap();
        let stderr = String::from_utf8_lossy(&output.stderr);
        assert!(output.status.success(), "git {arguments:?} failed: {stderr}");
        String::from_utf8_lossy(&output.stdout).trim().to_owned()
    }

    /// Writes one file and commits it. Returns the hash of the commit.
    pub(super) fn commit(&self, file: &str, content: impl AsRef<[u8]>, message: &str) -> String {
        fs::write(self.dir.path().join(file), content).unwrap();
        self.git(&["add", "--", file]);
        self.git(&["commit", "--quiet", "-m", message]);
        self.hash_of("HEAD")
    }

    /// Returns the full hash of the object that `name` names.
    pub(super) fn hash_of(&self, name: &str) -> String {
        self.git(&["rev-parse", name])
    }
}

/// Returns the topics of `commits`, in order.
pub(super) fn topics(commits: &[Commit]) -> Vec<&str> {
    commits.iter().map(|commit| commit.topic.as_str()).collect()
}

#[test]
fn tests_do_not_see_the_git_environment_around_them() {
    let mut command = Command::new("git");
    isolate(&mut command);
    let set: BTreeMap<&OsStr, Option<&OsStr>> = command.get_envs().collect();
    for (name, _) in env::vars_os().filter(|(name, _)| name.to_string_lossy().starts_with("GIT_")) {
        assert!(set.contains_key(name.as_os_str()), "{name:?} is inherited");
    }
    for name in ["GIT_CONFIG_GLOBAL", "XDG_CONFIG_HOME"] {
        assert_eq!(
            set.get(OsStr::new(name)),
            Some(&Some(OsStr::new("/dev/null"))),
            "{name}"
        );
    }
}
