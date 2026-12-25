//! Writes the result of a command.

use std::fs::{DirBuilder, File, OpenOptions};
use std::io::{self, Write as _};
use std::path::{Path, PathBuf};

use super::{Error, on_own_thread};

#[cfg(test)]
mod tests;

/// Writes `text` to `file`, which starts at `dir`, or to stdout. Returns the name of the place for a message.
pub(super) async fn write(dir: &Path, file: Option<PathBuf>, text: String) -> Result<String, Error> {
    let Some(file) = file else {
        write_stdout(text).await?;
        return Ok("stdout".to_owned());
    };
    let path = dir.join(file);
    let real_path = on_own_thread(move || write_file(&path, &text)).await??;
    Ok(real_path.display().to_string())
}

/// Writes `text` to stdout. A reader such as `less` can let this wait.
pub(super) async fn write_stdout(text: String) -> Result<(), Error> {
    let write = move || {
        let mut stdout = io::stdout().lock();
        stdout.write_all(text.as_bytes())?;
        stdout.flush()
    };
    accept_closed_pipe(on_own_thread(write).await?).map_err(Error::WriteStdout)
}

/// Makes a closed pipe no error: a reader that stops early, such as `head`, has all it wants.
fn accept_closed_pipe(result: io::Result<()>) -> io::Result<()> {
    match result {
        Err(error) if error.kind() == io::ErrorKind::BrokenPipe => Ok(()),
        result => result,
    }
}

/// Writes `text` to the file at `path`, creates its folders, and returns the path without links in its folders.
///
/// It writes over the old text in place, so a link stays a link and a file keeps its permissions.
pub(super) fn write_file(path: &Path, text: &str) -> Result<PathBuf, Error> {
    let mut folders = DirBuilder::new();
    folders.recursive(true);
    #[cfg(unix)]
    std::os::unix::fs::DirBuilderExt::mode(&mut folders, 0o750);
    path.parent()
        .map_or(Ok(()), |parent| folders.create(parent))
        .and_then(|()| open(path, OpenOptions::new().create(true).truncate(true)))
        .and_then(|mut file| file.write_all(text.as_bytes()))
        .map_err(|source| Error::WriteFile {
            path: path.to_owned(),
            source,
        })?;
    Ok(real_path(path).unwrap_or_else(|| path.to_owned()))
}

/// Writes `text` to a new config file at `path`. Anything that is already there stays, also a link to nothing.
pub(super) fn create_file(path: &Path, text: &str) -> Result<(), Error> {
    open(path, OpenOptions::new().create_new(true))
        .and_then(|mut file| file.write_all(text.as_bytes()))
        .map_err(|source| match source.kind() {
            io::ErrorKind::AlreadyExists => Error::ConfigExists(path.to_owned()),
            _ => Error::WriteFile {
                path: path.to_owned(),
                source,
            },
        })
}

/// Opens the file at `path` to write it. Without a mode, a CI job with an empty umask would let every user write a new
/// file.
fn open(path: &Path, options: &mut OpenOptions) -> io::Result<File> {
    #[cfg(unix)]
    std::os::unix::fs::OpenOptionsExt::mode(options, 0o644);
    options.write(true).open(path)
}

/// Returns `path` without links and `..` in its folders.
fn real_path(path: &Path) -> Option<PathBuf> {
    // On Windows, the result has the prefix `\\?\`, which many programs cannot read.
    if cfg!(windows) {
        return None;
    }
    Some(path.parent()?.canonicalize().ok()?.join(path.file_name()?))
}
