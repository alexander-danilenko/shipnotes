//! The command-line arguments.

use std::ffi::OsString;
use std::path::PathBuf;

use clap::error::ErrorKind;
use clap::{ArgAction, Args, CommandFactory as _, Parser, Subcommand, ValueEnum};

use crate::config::Override;

#[cfg(test)]
mod tests;

/// The part of the help that no single option explains.
const HELP: &str = r#"Configuration:
  The config is .shipnotes.toml in the root of the repository, with an optional
  .shipnotes.local.toml over it. To set a key for one run, use a variable or a
  flag. A flag wins over a variable, and a variable wins over the files.

  Variable: SHIPNOTES_ and the key in upper case, with "_" for each dot:
    SHIPNOTES_JIRA_FILTER_JQL="project = PROJ"
  Flag: the key with its dots, always with "=":
    --jira.filter.jql="project = PROJ"

  A list takes a JSON array. "=" replaces the list, "+=" adds to its end and
  "^=" adds to its start:
    --routing^='[{"subject":"/^chore/i","actions":["skip"]}]'

Exit codes:
  0  The notes are written.
  1  An error. There are no new notes.
  2  The notes are written, but the release gate failed.

Examples:
  # The notes since the last release tag:
  shipnotes

  # Everything after a tag, as JSON:
  shipnotes v1.0.0 --format=json

  # Copy the notes, and write no file:
  shipnotes -o - | pbcopy

  # Start at a branch that has the name of a command:
  shipnotes -- render"#;

/// Generate release notes from git history.
///
/// Reads the commits after REF up to HEAD, sorts them into groups with the
/// rules in .shipnotes.toml, and writes the notes as Markdown or JSON.
#[derive(Debug, Parser)]
#[command(
    name = "shipnotes",
    version,
    disable_version_flag = true, // The short form is -v here, and clap uses -V.
    disable_help_subcommand = true, // `help` can be a branch.
    args_conflicts_with_subcommands = true,
    args_override_self = true,
    verbatim_doc_comment,
    override_usage = "shipnotes [REF] [OPTIONS] [--<config.key>=<value>]...\n       shipnotes <COMMAND>",
    after_help = HELP
)]
pub(super) struct Arguments {
    /// The command. Without one, shipnotes generates notes.
    #[command(subcommand)]
    pub(super) command: Option<Command>,
    /// The options of a normal run.
    #[command(flatten)]
    pub(super) run: RunOptions,
    /// The config overrides, in the order of the command line.
    #[arg(skip)]
    pub(super) overrides: Vec<Override>,
    /// Show the version
    #[arg(short = 'v', long, action = ArgAction::Version)]
    version: Option<bool>,
}

/// The commands with a name.
#[derive(Debug, Subcommand)]
pub(super) enum Command {
    /// Write a config template (not available yet)
    Init {
        /// What the user wrote after the name.
        #[arg(hide = true, trailing_var_arg = true, allow_hyphen_values = true)]
        rest: Vec<OsString>,
    },
    /// Render saved JSON notes to Markdown (not available yet)
    Render {
        /// What the user wrote after the name.
        #[arg(hide = true, trailing_var_arg = true, allow_hyphen_values = true)]
        rest: Vec<OsString>,
    },
}

/// The options of a normal run. An empty value counts as not set, because a script can pass an empty variable.
#[derive(Debug, Args)]
pub(super) struct RunOptions {
    /// Where the range starts: a commit hash, HEAD~N, a branch or a tag. The
    /// notes begin after it. Without it: `git.last_ref` from the config, then the
    /// newest tag on the remote that HEAD contains
    #[arg(value_name = "REF", verbatim_doc_comment)]
    reference: Option<String>,
    /// Arguments that nobody asked for. `clap` calls them commands in its error, so [`parse`] refuses them.
    #[arg(hide = true)]
    extra: Vec<String>,
    /// The output file. A relative path starts at the repository folder, and "-"
    /// is stdout. Without it: SHIPNOTES.md or SHIPNOTES.json
    #[arg(short, long, value_name = "FILE", allow_hyphen_values = true, verbatim_doc_comment)]
    output: Option<OsString>,
    /// The output format
    #[arg(long, value_enum, default_value_t = Format::Markdown)]
    pub(super) format: Format,
    /// The git repository, with the config files in its root. Without it:
    /// `SHIPNOTES_REPO_DIR`, then the repository around the current folder
    #[arg(long, value_name = "DIR", allow_hyphen_values = true, verbatim_doc_comment)]
    repo_dir: Option<OsString>,
}

/// The output formats.
#[derive(Debug, Clone, Copy, PartialEq, Eq, ValueEnum)]
pub(super) enum Format {
    /// Markdown, written with `markdown.template`.
    #[value(help = None)]
    Markdown,
    /// The JSON document that the template reads.
    #[value(help = None)]
    Json,
}

impl RunOptions {
    /// Returns the start of the range from the command line.
    pub(super) fn reference(&self) -> Option<&str> {
        self.reference.as_deref().filter(|reference| !reference.is_empty())
    }

    /// Returns the output file as written, or `None` for stdout.
    pub(super) fn output(&self) -> Option<PathBuf> {
        let default = match self.format {
            Format::Markdown => "SHIPNOTES.md",
            Format::Json => "SHIPNOTES.json",
        };
        let path = set(self.output.as_ref()).unwrap_or_else(|| default.into());
        (path.as_os_str() != "-").then_some(path)
    }

    /// Returns the folder of the repository from the command line.
    pub(super) fn repo_dir(&self) -> Option<PathBuf> {
        set(self.repo_dir.as_ref())
    }
}

/// Returns the path in `value`, or `None` when it is empty.
fn set(value: Option<&OsString>) -> Option<PathBuf> {
    value.filter(|value| !value.is_empty()).map(PathBuf::from)
}

/// Reads the arguments, without the name of the program.
///
/// The config overrides come out first, because `clap` knows no config key. After `--`, nothing is a flag. The error is
/// also how `clap` returns the text of `--help` and `--version`.
pub(super) fn parse(arguments: impl IntoIterator<Item = OsString>) -> Result<Arguments, clap::Error> {
    let mut overrides = Vec::new();
    let mut others = vec![OsString::from("shipnotes")];
    let mut arguments = arguments.into_iter();
    for argument in arguments.by_ref() {
        let text = argument.to_str().unwrap_or_default();
        if let Some(found) = Override::from_flag(text) {
            overrides.push(found);
            continue;
        }
        if Override::from_flag(&format!("{text}=")).is_some() {
            let message = format!("the config flag '{text}' needs its value after '=', as in '{text}=<value>'");
            return Err(Arguments::command().error(ErrorKind::NoEquals, message));
        }
        let is_last_flag = text == "--";
        others.push(argument);
        if is_last_flag {
            break;
        }
    }
    others.extend(arguments);

    let mut parsed = Arguments::try_parse_from(others)?;
    if let Some(extra) = parsed.run.extra.first() {
        let message = format!("unexpected argument '{extra}': there can be only one REF");
        return Err(Arguments::command().error(ErrorKind::TooManyValues, message));
    }
    parsed.overrides = overrides;
    Ok(parsed)
}
