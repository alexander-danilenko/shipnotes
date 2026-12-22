//! Writes a starter config: `shipnotes init <template>`.

use clap::ValueEnum;

use super::args::InitOptions;
use super::{Console, Error, Outcome, generate, inputs, on_own_thread, output};

#[cfg(test)]
mod tests;

/// The templates that `init` can write. Their docs are the help for the user.
///
/// The built-in default config is not one of them: a copy in a repository would keep its old values when a new version
/// of shipnotes changes them.
#[derive(Debug, Clone, Copy, PartialEq, Eq, ValueEnum)]
#[value(rename_all = "snake_case")]
pub(super) enum Template {
    /// Conventional Commits, without Jira
    Conventional,
    /// Each subject starts with a Jira key
    JiraSimple,
    /// Conventional Commits with Jira keys
    JiraConventional,
    /// A demo with most keys filled in
    Example,
}

impl Template {
    /// Returns the config to write. Its links name the files of `version`, so that an editor checks the config with the
    /// schema of the program that wrote it.
    fn config(self, version: &str) -> String {
        let text = match self {
            Self::Conventional => include_str!("../../templates/conventional.toml"),
            Self::JiraSimple => include_str!("../../templates/jira_simple.toml"),
            Self::JiraConventional => include_str!("../../templates/jira_conventional.toml"),
            Self::Example => include_str!("../../templates/example.toml"),
        };
        text.replace("/master/", &format!("/{}/", generate::git_ref(version)))
    }
}

/// Writes the template as `.shipnotes.toml` in the root of the repository, and tells what to do next. It never replaces
/// a config, and it never changes `.gitignore`.
pub(super) async fn run(options: InitOptions, console: &mut Console<'_>) -> Result<Outcome, Error> {
    let dir = inputs::repository_dir(options.repo_dir(), &inputs::environment())?;
    let path = dir.join(".shipnotes.toml");
    let text = options.template.config(env!("CARGO_PKG_VERSION"));
    let new_file = path.clone();
    on_own_thread(move || output::create_file(&new_file, &text)).await??;

    console.success(&format!("✨ Wrote {}", path.display()));
    console.note("Next: change it to fit your repository, commit it, and run `shipnotes`.");
    console.note(
        "Add .shipnotes.local.toml and your env files to .gitignore: they are for your own settings and secrets.",
    );
    for old in [".shipnotes.yml", ".shipnotes.yaml"].map(|name| dir.join(name)) {
        if old.is_file() {
            console.warn(&format!(
                "This version does not read {}. Copy the settings that you still need to the new file.",
                old.display()
            ));
        }
    }
    // Unlike the main file, a local one is refused even beside the new config.
    for old in [".shipnotes.local.yml", ".shipnotes.local.yaml"].map(|name| dir.join(name)) {
        if old.is_file() {
            console.warn(&format!(
                "This version cannot read {}, and stops when it finds it. Write it again as .shipnotes.local.toml.",
                old.display()
            ));
        }
    }
    Ok(Outcome::Success)
}
