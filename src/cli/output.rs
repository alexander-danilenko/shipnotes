//! Writes the result of a command.

use std::fs::{DirBuilder, OpenOptions};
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
fn write_file(path: &Path, text: &str) -> Result<PathBuf, Error> {
    let (mut folders, mut file) = (DirBuilder::new(), OpenOptions::new());
    folders.recursive(true);
    file.write(true).create(true).truncate(true);
    // Without these, a CI job with an empty umask would let every user write the new file.
    #[cfg(unix)]
    {
        use std::os::unix::fs::{DirBuilderExt as _, OpenOptionsExt as _};

        folders.mode(0o750);
        file.mode(0o644);
    }
    path.parent()
        .map_or(Ok(()), |parent| folders.create(parent))
        .and_then(|()| file.open(path)?.write_all(text.as_bytes()))
        .map_err(|source| Error::WriteFile {
            path: path.to_owned(),
            source,
        })?;
    Ok(real_path(path).unwrap_or_else(|| path.to_owned()))
}

/// Returns `path` without links and `..` in its folders.
fn real_path(path: &Path) -> Option<PathBuf> {
    // On Windows, the result has the prefix `\\?\`, which many programs cannot read.
    if cfg!(windows) {
        return None;
    }
    Some(path.parent()?.canonicalize().ok()?.join(path.file_name()?))
}
