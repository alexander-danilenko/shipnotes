//! Loads the configuration: layers, overrides and validation, down to one typed [`Config`].
//!
//! The layers, lowest first: the built-in default (`templates/default.toml`), `.shipnotes.toml`,
//! `.shipnotes.local.toml`, `SHIPNOTES_*` variables and `--<dotted.key>=` flags. All of them merge into one tree in
//! which each value keeps its [`Source`], and one decoder reads that tree. So every problem can say where the value
//! came from.
//!
//! [`Layers::read`] checks the default with the main file, then the local file over them. [`Layers::finalize`] adds
//! the overrides and checks again, now with the values that a run requires. Each of these three [`Gate`]s reports all
//! of its problems at once.
//!
//! A problem never shows the value itself, only its key and source, because the value can be a secret.

use std::collections::BTreeMap;
use std::fmt;
use std::path::{Path, PathBuf};
use std::sync::Arc;
use std::{fs, io};

use thiserror::Error;

mod decode;
mod environment;
mod model;
mod overrides;
mod schema;
#[cfg(test)]
mod tests;
mod tree;

pub use model::{
    Config, Connection, FailCheck, Filter, Git, Github, Group, Jira, JiraField, Markdown, Preprocessor, Project, Secret,
};
pub use overrides::Override;
pub use schema::schema;
pub use tree::{Problem, Source};

use tree::{Node, Value};

/// The environment variables by name. They are an input, so that nothing here depends on the process.
pub type Environment = BTreeMap<String, String>;

/// The built-in default config. It holds every default, and it documents every key.
const DEFAULT: &str = include_str!("../templates/default.toml");

/// The points where the config is checked. Each one sees more layers than the one before.
#[derive(Debug, Clone, Copy, PartialEq, Eq, PartialOrd, Ord)]
pub enum Gate {
    /// The default and the main file.
    Main,
    /// The local file over them.
    Local,
    /// Everything, with the variables and the flags. Only this gate requires values to be present.
    Overrides,
}

impl fmt::Display for Gate {
    fn fmt(&self, formatter: &mut fmt::Formatter<'_>) -> fmt::Result {
        formatter.write_str(match self {
            Self::Main => ".shipnotes.toml over the built-in default",
            Self::Local => "with .shipnotes.local.toml",
            Self::Overrides => "with the environment variables and the flags",
        })
    }
}

/// Why the config cannot be used.
#[derive(Debug, Error)]
pub enum Error {
    /// A config file or an env file exists, but cannot be read.
    #[error("could not read {}: {reason}", path.display())]
    Read {
        /// The file.
        path: PathBuf,
        /// What the system says. It is in the message, so it is not a source.
        reason: io::Error,
    },
    /// There is a YAML config of shipnotes 1 and no TOML config beside it.
    #[error(
        "{} is a config of shipnotes 1, which this version cannot read. Write it again as TOML in {wanted}{}",
        found.display(),
        init_advice(wanted)
    )]
    OldFormat {
        /// The YAML file.
        found: PathBuf,
        /// The name of the TOML file to write.
        wanted: String,
    },
    /// An env file is in the home folder, but no variable names that folder.
    #[error("could not find the env file {path:?}: the variable {variable}, which names the home folder, is not set")]
    NoHome {
        /// The path from `env_files`.
        path: String,
        /// The variable that is missing.
        variable: &'static str,
    },
    /// Values are wrong or missing.
    #[error("the config is not valid ({gate}):\n  {}", list(problems))]
    Invalid {
        /// Where the check failed.
        gate: Gate,
        /// Every problem found there, in the order of the layers and lines.
        problems: Vec<Problem>,
    },
}

/// Returns the end of the message about an old config. `shipnotes init` writes only the main file.
fn init_advice(wanted: &str) -> &'static str {
    if wanted == ".shipnotes.toml" {
        ", or start from a template with `shipnotes init <template>`"
    } else {
        ""
    }
}

impl Error {
    /// Makes the error for the problems of a gate, and sorts them.
    fn invalid(gate: Gate, mut problems: Vec<Problem>) -> Self {
        problems.sort_by(|one, other| one.source.cmp(&other.source));
        Self::Invalid { gate, problems }
    }
}

/// Writes each problem on its own line.
fn list(problems: &[Problem]) -> String {
    let lines: Vec<String> = problems.iter().map(ToString::to_string).collect();
    lines.join("\n  ")
}

/// The merged config files, checked, but without the overrides.
pub struct Layers {
    /// Whether there is a `.shipnotes.toml`. Without it, there are usually no groups and no rules.
    pub has_main_file: bool,
    /// A warning for the user when the main file, which is meant to be committed, holds the Jira token itself.
    pub committed_token_warning: Option<String>,
    /// The folder of the config files. Relative env files start there.
    dir: PathBuf,
    /// The default, the main file and the local file, merged.
    tree: Node,
}

impl Layers {
    /// Reads the config files in `dir`, the root of the repository. Both are optional.
    ///
    /// # Errors
    ///
    /// Fails when a file cannot be read or is not valid, and when a YAML file is there without its TOML file.
    pub fn read(dir: &Path) -> Result<Self, Error> {
        let main = read_file(dir, ".shipnotes")?;
        let local = read_file(dir, ".shipnotes.local")?;

        let mut layers = Self {
            has_main_file: main.is_some(),
            committed_token_warning: None,
            dir: dir.to_owned(),
            tree: parse(DEFAULT, |line| Source::Default { line }, Gate::Main)?,
        };
        if let Some((path, text)) = main {
            let tree = parse_file(&path, &text, Gate::Main)?;
            layers.committed_token_warning = committed_token_warning(&path, &tree);
            layers.tree.merge(tree);
        }
        decode::decode(&layers.tree, Gate::Main, Vec::new())?;

        if let Some((path, text)) = local {
            layers.tree.merge(parse_file(&path, &text, Gate::Local)?);
            decode::decode(&layers.tree, Gate::Local, Vec::new())?;
        }
        Ok(layers)
    }

    /// Applies the overrides and returns the config, ready to use.
    ///
    /// The env files are found first, because an override can change `env_files`. Their variables join `environment`,
    /// where a real variable wins over every file. Then the `SHIPNOTES_*` variables apply, then `flags`, in order.
    ///
    /// # Errors
    ///
    /// Fails when an env file cannot be read, and when the final config is not valid or a required value is missing.
    pub fn finalize(self, environment: &Environment, flags: &[Override]) -> Result<Config, Error> {
        let apply = |environment: &Environment| {
            let mut tree = self.tree.clone();
            let overrides = overrides::from_environment(environment);
            let problems = overrides::apply(&mut tree, overrides.iter().chain(flags));
            (tree, problems)
        };
        // The second pass finds the problems of this one again.
        let (tree, _) = apply(environment);
        let environment = environment::with_files(environment, &self.dir, &env_files(&tree))?;

        let (mut tree, mut problems) = apply(&environment);
        environment::expand(&mut tree, "", &environment, &mut problems);
        decode::decode(&tree, Gate::Overrides, problems)
    }
}

/// Reads `<name>.toml` in `dir`, or returns `None` when there is none.
fn read_file(dir: &Path, name: &str) -> Result<Option<(Arc<Path>, String)>, Error> {
    let path = dir.join(format!("{name}.toml"));
    match fs::read_to_string(&path) {
        Ok(text) => return Ok(Some((path.into(), text))),
        Err(reason) if reason.kind() == io::ErrorKind::NotFound => {}
        Err(reason) => return Err(Error::Read { path, reason }),
    }
    for extension in ["yml", "yaml"] {
        let found = dir.join(format!("{name}.{extension}"));
        if found.is_file() {
            return Err(Error::OldFormat {
                found,
                wanted: format!("{name}.toml"),
            });
        }
    }
    Ok(None)
}

/// Parses a config file.
fn parse_file(path: &Arc<Path>, text: &str, gate: Gate) -> Result<Node, Error> {
    let source = |line| Source::File {
        gate,
        path: Arc::clone(path),
        line,
    };
    parse(text, source, gate)
}

/// Parses one layer. Its syntax errors fail `gate`.
fn parse(text: &str, source: impl Fn(usize) -> Source, gate: Gate) -> Result<Node, Error> {
    Node::parse(text, source).map_err(|problems| Error::invalid(gate, problems))
}

/// Returns a warning when the tree of the main file holds the Jira token itself, and not a reference to it.
fn committed_token_warning(path: &Path, tree: &Node) -> Option<String> {
    let Value::String(token) = &tree.at("jira.token")?.value else {
        return None;
    };
    (!token.is_empty() && environment::reference(token).is_none()).then(|| {
        format!(
            "{}: jira.token is a plain value in a committed file. Move it to an env file and refer to it as ${{NAME}}, \
            or move it to .shipnotes.local.toml",
            path.display()
        )
    })
}

/// Returns the paths in `env_files`. The decoder reports the items that are not strings.
fn env_files(tree: &Node) -> Vec<String> {
    let Some(Value::List(items)) = tree.at("env_files").map(|node| &node.value) else {
        return Vec::new();
    };
    items
        .iter()
        .filter_map(|item| match &item.value {
            Value::String(path) => Some(path.clone()),
            _ => None,
        })
        .collect()
}
