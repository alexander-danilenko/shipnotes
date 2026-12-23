//! Settles what a run reads: the folder, the config, the GitHub repository, the shipped ref and the range.
//!
//! A value that the config leaves open comes from git. Such a guess can be wrong, so the console names it.

use std::path::{Path, PathBuf};
use std::{env, path};

use url::Url;

use super::{Console, Error};
use crate::config::{self, Config, Environment, Layers, Override};
use crate::git::{self, Repository, parse_github_spec};
use crate::notes::model::{RangeEnd, RangeStart, RangeStartSource, Run, ShippedRef, ShippedRefSource};

/// Returns the environment variables of the process.
pub(super) fn environment() -> Environment {
    env::vars_os()
        .map(|(name, value)| {
            (
                name.to_string_lossy().into_owned(),
                value.to_string_lossy().into_owned(),
            )
        })
        .collect()
}

/// Finds the folder of the repository: `flag`, then `SHIPNOTES_REPO_DIR`, then the one around the current folder.
pub(super) fn repository_dir(flag: Option<PathBuf>, environment: &Environment) -> Result<PathBuf, Error> {
    let from_variable = || {
        let dir = environment.get("SHIPNOTES_REPO_DIR")?;
        (!dir.is_empty()).then(|| dir.into())
    };
    if let Some(dir) = flag.or_else(from_variable) {
        return path::absolute(dir).map_err(Error::CurrentFolder);
    }
    let current = env::current_dir().map_err(Error::CurrentFolder)?;
    // A worktree and a submodule have a `.git` file, not a folder.
    let root = current.ancestors().find(|dir| dir.join(".git").exists());
    Ok(root.map_or_else(|| current.clone(), Path::to_owned))
}

/// Loads the config of the repository in `dir`, and says what the user should know about it.
pub(super) fn load_config(
    dir: &Path,
    environment: &Environment,
    overrides: &[Override],
    console: &mut Console<'_>,
) -> Result<Config, Error> {
    let layers = Layers::read(dir)?;
    if !layers.has_main_file {
        console.note(
            "No .shipnotes.toml found, so the defaults apply. They have no groups and no routing rules. To sort the \
            commits, run `shipnotes init <template>`.",
        );
    }
    if let Some(warning) = &layers.committed_token_warning {
        console.warn(warning);
    }
    Ok(layers.finalize(environment, overrides)?)
}

/// Finds the web page of the GitHub repository. Without one, the notes have no links. `is_required` makes
/// a missing repository, or one that is not on github.com, an error.
pub(super) async fn repository_url(
    repository: &Repository,
    github: &config::Github,
    is_required: bool,
    console: &mut Console<'_>,
) -> Result<Option<String>, Error> {
    let page = match &github.repo {
        Some(spec) => Some(parse_github_spec(spec).ok_or(Error::ConfigValue {
            key: "github.repo",
            expected: "a URL, an SSH remote or org/repo",
        })?),
        None => repository.github_base_url().await,
    };
    match &page {
        None if is_required => {
            return Err(Error::NeedsGithub(
                "github.repo and the git remote name none".to_owned(),
            ));
        }
        Some(page) if is_required && !is_on_github(page) => {
            return Err(Error::NeedsGithub(format!("{page} is not")));
        }
        None => console.warn(
            "No GitHub repository in github.repo or the git remote: the notes have no links to commits and pull \
            requests.",
        ),
        Some(page) if !is_on_github(page) => console.warn(&format!(
            "{page} is not on github.com: the links to commits and pull requests have the form that GitHub uses, and \
            may not work there."
        )),
        Some(_) => {}
    }
    Ok(page)
}

/// Tells whether the web page of a repository is on github.com.
fn is_on_github(page: &str) -> bool {
    Url::parse(page).is_ok_and(|url| url.host_str() == Some("github.com"))
}

/// Settles the shipped ref and the range, and records where each came from. `reference` is the start of the range from
/// the command line.
pub(super) async fn run_record(
    repository: &Repository,
    config: &Config,
    reference: Option<&str>,
    console: &mut Console<'_>,
) -> Result<Run, Error> {
    let git = &config.git;
    let shipped_ref = shipped_ref(repository, git.shipped_ref.as_deref(), console).await?;
    let range_start = range_start(repository, git, reference, console).await?;
    let head = "HEAD".to_owned();
    Ok(Run {
        range_start,
        range_end: RangeEnd {
            hash: commit_hash(repository, &head).await?,
            r#ref: head,
        },
        shipped_ref,
        // A URL here could have a password in it.
        remote: git
            .remote
            .clone()
            .filter(|remote| git::is_ref_name(remote))
            .unwrap_or_default(),
        jira_filter_jql: config.jira.filter_query().unwrap_or_default().to_owned(),
        // `notes::build` sets it, because it knows the Jira site.
        jira_filter_url: String::new(),
    })
}

/// Settles which branch or tag has the released work: `configured`, else the default branch. A wrong one finds nothing
/// in silence, so the console always names it.
async fn shipped_ref(
    repository: &Repository,
    configured: Option<&str>,
    console: &mut Console<'_>,
) -> Result<ShippedRef, Error> {
    if let Some(name) = configured {
        if !git::is_ref_name(name) {
            return Err(Error::ConfigValue {
                key: "git.shipped_ref",
                expected: "the name of a branch or a tag, such as origin/main",
            });
        }
        console.note(&format!("Reading already released work from {name}."));
        return Ok(ShippedRef {
            r#ref: name.to_owned(),
            source: ShippedRefSource::Config,
        });
    }
    let Some(name) = repository.default_branch().await else {
        console.warn(
            "No release branch in git.shipped_ref or the git remote: shipnotes does not look for commits that were \
            cherry-picked to a release.",
        );
        return Ok(ShippedRef {
            r#ref: String::new(),
            source: ShippedRefSource::None,
        });
    };
    console.note(&format!(
        "Reading already released work from {name}, the default branch. Set git.shipped_ref to change it."
    ));
    Ok(ShippedRef {
        r#ref: name,
        source: ShippedRefSource::DefaultBranch,
    })
}

/// Settles where the range starts: `reference`, then `git.last_ref`, then the newest release tag.
async fn range_start(
    repository: &Repository,
    git: &config::Git,
    reference: Option<&str>,
    console: &mut Console<'_>,
) -> Result<RangeStart, Error> {
    let named = [
        (reference, RangeStartSource::Argument),
        (git.last_ref.as_deref(), RangeStartSource::LastRef),
    ];
    for (name, source) in named {
        if let Some(name) = name {
            return Ok(RangeStart {
                r#ref: name.to_owned(),
                hash: commit_hash(repository, name).await?,
                source,
            });
        }
    }
    let tag = repository.newest_reachable_tag(git.remote.as_deref()).await?;
    console.note(&format!("Starting after the last release tag, {}.", tag.name));
    Ok(RangeStart {
        // The tag itself can be missing here, but not the object that it names.
        hash: commit_hash(repository, &tag.hash).await?,
        r#ref: tag.name,
        source: RangeStartSource::NewestTag,
    })
}

/// Returns the full hash of the commit that `reference` names.
async fn commit_hash(repository: &Repository, reference: &str) -> Result<String, Error> {
    let hash = repository.resolve_commit(reference).await?;
    hash.ok_or_else(|| Error::UnknownCommit(reference.to_owned()))
}
