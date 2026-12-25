//! The env files and the references.

use std::error::Error;

use proptest::prelude::*;

use super::*;
use crate::config::tests::environment;

#[test]
fn a_line_sets_a_variable_or_nothing() {
    let cases = [
        ("FOO=bar", Some(("FOO", "bar"))),
        ("  FOO = bar  ", Some(("FOO", "bar"))),
        ("export FOO=bar", Some(("FOO", "bar"))),
        ("FOO=\"quoted value\"", Some(("FOO", "quoted value"))),
        ("FOO='single'", Some(("FOO", "single"))),
        ("FOO=", Some(("FOO", ""))),
        ("FOO=''", Some(("FOO", ""))),
        ("URL=https://x?a=b", Some(("URL", "https://x?a=b"))),
        ("FOO=\"open", Some(("FOO", "\"open"))),
        ("FOO=\"", Some(("FOO", "\""))),
        ("FOO=\"mixed'", Some(("FOO", "\"mixed'"))),
        ("# FOO=bar", None),
        ("   ", None),
        ("JUSTTEXT", None),
        ("=value", None),
    ];
    for (line, expected) in cases {
        assert_eq!(parse_line(line), expected, "{line}");
    }
}

proptest! {
    #[test]
    fn a_quoted_value_comes_back_as_written(name in "[A-Z_][A-Z0-9_]{0,8}", value in "[^\r\n]{0,20}") {
        for line in [format!("{name}=\"{value}\""), format!(" export {name} = '{value}' ")] {
            prop_assert_eq!(parse_line(&line), Some((name.as_str(), value.as_str())));
        }
    }

    #[test]
    fn a_line_never_gives_a_name_that_is_empty_or_has_space_around_it(line in ".*") {
        if let Some((name, _)) = parse_line(&line) {
            prop_assert!(!name.is_empty() && name.trim() == name && !name.contains('='));
        }
    }
}

#[test]
fn the_first_file_wins_and_a_real_variable_wins_over_every_file() -> Result<(), Box<dyn Error>> {
    let (base, home) = (tempfile::tempdir()?, tempfile::tempdir()?);
    let absolute = home.path().join("absolute.env");
    fs::write(base.path().join(".env.local"), "FIRST=local\r\n")?;
    fs::write(base.path().join(".env"), "FIRST=shared\nSHARED=shared\nREAL=file\n")?;
    fs::write(home.path().join(".env.home"), b"HOME_FILE=home\n# caf\xe9\n")?;
    fs::write(&absolute, "ABSOLUTE=absolute")?;
    let real = environment(&[("REAL", "real"), (HOME, &home.path().to_string_lossy())]);
    let files = [
        ".env.local",
        ".env",
        "~/.env.home",
        &absolute.to_string_lossy(),
        "missing.env",
        "~/missing.env",
    ]
    .map(str::to_owned);

    let all = with_files(&real, base.path(), &files)?;

    for (name, value) in [
        ("FIRST", "local"),
        ("SHARED", "shared"),
        ("REAL", "real"),
        ("HOME_FILE", "home"),
        ("ABSOLUTE", "absolute"),
    ] {
        assert_eq!(all.get(name).map(String::as_str), Some(value), "{name}");
    }
    Ok(())
}

#[test]
fn an_env_file_that_cannot_be_read_is_an_error() -> Result<(), Box<dyn Error>> {
    let dir = tempfile::tempdir()?;
    fs::create_dir(dir.path().join(".env"))?;

    let error = with_files(&Environment::new(), dir.path(), &[".env".to_owned()]).unwrap_err();

    assert!(error.to_string().starts_with("could not read "));
    assert!(error.to_string().contains("/.env: "));
    Ok(())
}

#[test]
fn a_file_in_the_home_folder_needs_the_variable_that_names_it() {
    let error = with_files(&Environment::new(), Path::new("."), &["~/.env".to_owned()]).unwrap_err();

    assert_eq!(
        error.to_string(),
        format!("could not find the env file \"~/.env\": the variable {HOME}, which names the home folder, is not set")
    );
}

#[test]
fn only_a_whole_value_is_a_reference() {
    let cases = [
        ("$A", Some("A")),
        ("${A_1}", Some("A_1")),
        ("$_a", Some("_a")),
        ("$1A", None),
        ("$", None),
        ("${}", None),
        ("${A", None),
        ("$A}", None),
        ("a$A", None),
        ("$A b", None),
        ("/x$/", None),
        ("A", None),
    ];
    for (value, expected) in cases {
        assert_eq!(reference(value), expected, "{value}");
    }
}
