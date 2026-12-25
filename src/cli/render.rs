//! Renders saved notes to Markdown again: `shipnotes render`.

use std::path::Path;
use std::{fs, io};

use super::args::RenderOptions;
use super::{Console, Error, Outcome, generate, inputs, on_own_thread, output};
use crate::config::Override;
use crate::render::{json, markdown};

/// Reads the notes and the template, and writes the Markdown. It changes no value of the notes, and a gate failure in
/// them has no effect on the exit code.
pub(super) async fn run(
    options: RenderOptions,
    overrides: &[Override],
    console: &mut Console<'_>,
) -> Result<Outcome, Error> {
    let environment = inputs::environment();
    let dir = inputs::repository_dir(options.repo_dir(), &environment)?;
    console.header();
    let config = inputs::load_config(&dir, &environment, overrides, console)?;

    let (template, template_file) = match options.template() {
        None => (config.markdown.template, None),
        Some(file) => {
            let (name, text) = read_input(&dir, &file).await?;
            if text.is_empty() {
                return Err(Error::EmptyTemplate(name));
            }
            (text, Some(name))
        }
    };
    let output_file = options.output();
    let (input, text) = read_input(&dir, &options.notes).await?;
    let notes = json::read(&text).map_err(|source| Error::SavedNotes { input, source })?;

    // A template can loop for a long time.
    let render = move || markdown::render(&template, &notes, &generate::schema_url(env!("CARGO_PKG_VERSION")));
    let markdown = on_own_thread(render).await?.map_err(|source| match template_file {
        Some(file) => Error::TemplateFile { file, source },
        None => Error::Template(source),
    })?;
    let written_to = output::write(&dir, output_file, markdown).await?;
    console.success("\n✨ Rendered release notes");
    console.note(&format!("📄 Written to: {written_to}"));
    Ok(Outcome::Success)
}

/// Reads all of `file`, which starts at `dir`, or of stdin when it is `-`. Returns its name for a message and its text.
async fn read_input(dir: &Path, file: &Path) -> Result<(String, String), Error> {
    let path = (file.as_os_str() != "-").then(|| dir.join(file));
    let input = path
        .as_ref()
        .map_or_else(|| "stdin".to_owned(), |path| path.display().to_string());
    // Stdin and a pipe can wait for their writer.
    let read = move || match path {
        Some(path) => fs::read_to_string(path),
        None => io::read_to_string(io::stdin().lock()),
    };
    match on_own_thread(read).await? {
        Ok(text) => Ok((input, text)),
        Err(source) => Err(Error::ReadInput { input, source }),
    }
}
