//! `shipnotes init`, and a run with the config that it wrote.

use super::*;

/// Makes a repository without a config.
fn fixture() -> Fallible<Fixture> {
    let fixture = Fixture::new()?;
    fs::remove_file(fixture.repo.join(".shipnotes.yml"))?;
    Ok(fixture)
}

#[test]
fn init_writes_a_config_that_the_next_run_uses() -> Fallible {
    let fixture = fixture()?;
    fs::create_dir(fixture.repo.join("nested"))?;
    fixture.write(".gitignore", "target\n")?;

    let mut command = fixture.shipnotes(&["init", "conventional"]);
    let run = Run::of(command.current_dir(fixture.repo.join("nested")))?;

    assert_eq!((run.code, run.stdout.as_str()), (Some(0), ""), "{}", run.stderr);
    let written = format!("✨ Wrote {}\nNext: ", fixture.repo.join(".shipnotes.yml").display());
    assert!(run.stderr.starts_with(&written), "{}", run.stderr);
    assert!(
        run.stderr
            .contains("Add .shipnotes.local.yml and your env files to .gitignore")
    );
    assert_eq!(fixture.read(".gitignore")?, "target\n");
    let notes = fixture.run(&["-o", "-"])?;
    assert_eq!(notes.code, Some(0), "{}", notes.stderr);
    for group in ["Features", "Fixes", "Chores"] {
        assert!(notes.stdout.contains(&format!("### {group}\n")), "{}", notes.stdout);
    }
    Ok(())
}

#[test]
fn init_never_replaces_a_config() -> Fallible {
    let fixture = Fixture::new()?;
    fixture.assert_fails(
        &["init", "example"],
        ".shipnotes.yml already exists, and init never replaces a config",
    )?;
    assert_eq!(fixture.read(".shipnotes.yml")?, CONFIG);

    // The other ending is a config too. With both, the next run would stop.
    fs::rename(
        fixture.repo.join(".shipnotes.yml"),
        fixture.repo.join(".shipnotes.yaml"),
    )?;
    fixture.assert_fails(&["init", "example"], ".shipnotes.yaml already exists")?;
    assert!(!fixture.repo.join(".shipnotes.yml").exists());
    Ok(())
}

#[cfg(unix)]
#[test]
fn init_does_not_write_through_a_link_to_nothing() -> Fallible {
    let fixture = fixture()?;
    std::os::unix::fs::symlink("elsewhere.yml", fixture.repo.join(".shipnotes.yml"))?;
    fixture.assert_fails(&["init", "example"], ".shipnotes.yml already exists")?;
    assert!(!fixture.repo.join("elsewhere.yml").exists());
    Ok(())
}

#[test]
fn init_writes_into_the_folder_of_the_flag_and_creates_no_folder() -> Fallible {
    let fixture = fixture()?;
    fs::create_dir(fixture.repo.join("other"))?;

    let run = fixture.run(&["init", "jira_simple", "--repo-dir", "other"])?;

    assert_eq!(run.code, Some(0), "{}", run.stderr);
    assert!(fixture.read("other/.shipnotes.yml")?.contains("\"jira_simple\""));
    assert!(!fixture.repo.join(".shipnotes.yml").exists());
    fixture.assert_fails(&["init", "example", "--repo-dir", "missing"], "could not write ")
}

#[test]
fn the_help_of_init_describes_each_template() -> Fallible {
    let run = fixture()?.run(&["init", "--help"])?;
    assert_eq!((run.code, run.stderr.as_str()), (Some(0), ""));
    for line in [
        "conventional",
        "jira_simple",
        "jira_conventional",
        "example",
        "--repo-dir <DIR>",
    ] {
        assert!(run.stdout.contains(line), "{}", run.stdout);
    }
    assert!(!run.stdout.contains("default"), "{}", run.stdout);
    Ok(())
}
