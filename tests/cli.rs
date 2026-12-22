//! Runs the built `shipnotes` binary end to end.

use std::io;
use std::process::Command;

#[test]
fn reports_the_version_and_fails_until_v2_is_implemented() -> io::Result<()> {
    let output = Command::new(env!("CARGO_BIN_EXE_shipnotes")).output()?;

    let expected = format!(
        "shipnotes {}: the Rust version is not implemented yet\n",
        env!("CARGO_PKG_VERSION")
    );
    assert_eq!(String::from_utf8_lossy(&output.stderr), expected);
    assert!(output.stdout.is_empty(), "stdout is for the notes only");
    assert_eq!(output.status.code(), Some(1));
    Ok(())
}
