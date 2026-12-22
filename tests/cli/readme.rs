//! The config examples in `README.md`.

use super::*;

#[test]
fn every_config_in_the_readme_renders_notes() -> Fallible {
    let readme = include_str!("../../README.md");
    let examples: Vec<&str> = readme
        .split("```toml\n")
        .skip(1)
        .filter_map(|rest| rest.split("```").next())
        .collect();
    assert_ne!(examples.len(), 0, "the README has no TOML example");

    let fixture = Fixture::new()?;
    fixture.write(
        "notes.json",
        include_str!("../../testdata/golden/tickets_across_groups.json.golden"),
    )?;
    for example in examples {
        fixture.write(".shipnotes.toml", example)?;
        let mut command = fixture.shipnotes(&["render", "notes.json", "-o", "-"]);
        // Most examples show only a part of a config, and some of the keys in them need Jira.
        command.envs([
            ("SHIPNOTES_JIRA_ENABLED", "true"),
            ("SHIPNOTES_JIRA_BASE_URL", "https://acme.atlassian.net"),
            ("SHIPNOTES_JIRA_EMAIL", "me@acme.com"),
            ("SHIPNOTES_JIRA_TOKEN", "s3cret"),
            ("SHIPNOTES_JIRA_FILTER_JQL", "project = PROJ"),
        ]);
        let run = Run::of(&mut command)?;
        assert_eq!(run.code, Some(0), "{example}\n{}", run.stderr);
        assert!(
            run.stdout.contains("PROJ-1: add login form"),
            "{example}\n{}",
            run.stdout
        );
    }
    Ok(())
}
