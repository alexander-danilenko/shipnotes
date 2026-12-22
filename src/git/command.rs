//! Starts every process of this module.

use std::path::Path;
use std::process::Stdio;

use tokio::process::Command;

use super::Error;

/// Prepares `git` with `arguments` in `dir`. The caller checks each argument that comes from a user.
pub(super) fn git(dir: &Path, arguments: &[&str]) -> Command {
    let mut command = command("git", arguments);
    // Nobody may be there to type a password, so git does not ask in the terminal. Credential helpers, askpass programs
    // and SSH still work, and the last two can ask.
    command.current_dir(dir).env("GIT_TERMINAL_PROMPT", "0");
    // It wins over the `--unified` option, so it would change the patches that are compared.
    command.env_remove("GIT_DIFF_OPTS");
    command
}

/// Prepares `ssh` with `arguments`.
pub(super) fn ssh(arguments: &[&str]) -> Command {
    command("ssh", arguments)
}

/// Prepares `program` with no input, with its output captured, and to be killed when the caller stops waiting.
fn command(program: &str, arguments: &[&str]) -> Command {
    let mut command = Command::new(program);
    #[cfg(test)]
    super::tests::isolate(command.as_std_mut());
    command
        .args(arguments)
        .stdin(Stdio::null())
        .stdout(Stdio::piped())
        .stderr(Stdio::piped())
        .kill_on_drop(true);
    command
}

/// Runs `command` and returns what it prints.
pub(super) async fn output(mut command: Command) -> Result<String, Error> {
    let program = command.as_std().get_program().to_string_lossy().into_owned();
    let subcommand = command.as_std().get_args().next().unwrap_or_default();
    let name = format!("{program} {}", subcommand.to_string_lossy());
    let failed_to_run = |source| Error::Run {
        program: program.clone(),
        source,
    };

    let child = command.spawn().map_err(failed_to_run)?;
    // The command holds our copy of the pipe in `pipe`. The reader sees the end only after every copy is closed.
    drop(command);
    let output = child.wait_with_output().await.map_err(failed_to_run)?;
    if output.status.success() {
        return Ok(text(&output.stdout));
    }
    let stderr = text(&output.stderr);
    Err(Error::Failed {
        command: name,
        code: output.status.code(),
        reason: match stderr.trim() {
            "" => output.status.to_string(),
            message => message.to_owned(),
        },
    })
}

/// Runs `producer | consumer` and returns what `consumer` prints. The data does not go through this process.
pub(super) async fn pipe(mut producer: Command, mut consumer: Command) -> Result<String, Error> {
    let (reader, writer) = std::io::pipe().map_err(|source| Error::Run {
        program: "a pipe".to_owned(),
        source,
    })?;
    producer.stdout(writer);
    consumer.stdin(reader);
    let (_, printed) = tokio::try_join!(output(producer), output(consumer))?;
    Ok(printed)
}

/// Decodes UTF-8 with one replacement character for each invalid byte, which is part of the output contract.
/// `String::from_utf8_lossy` writes fewer of them.
fn text(bytes: &[u8]) -> String {
    let mut text = String::with_capacity(bytes.len());
    for chunk in bytes.utf8_chunks() {
        text.push_str(chunk.valid());
        text.extend(chunk.invalid().iter().map(|_| char::REPLACEMENT_CHARACTER));
    }
    text
}

#[cfg(test)]
mod tests;
