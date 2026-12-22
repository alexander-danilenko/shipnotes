//! The files, the layers and the gates, from the config folder to the typed config.

use std::error::Error as _;

use tempfile::TempDir;

use super::*;
use crate::routing::Commit;

/// A Jira that is on and has everything it needs.
pub(super) const JIRA: &str = r#"
[jira]
enabled = true
base_url = "https://acme.atlassian.net"
email = "me@acme.com"
token = "s3cret"
"#;

/// Writes each `(name, content)` file into a new folder.
fn folder(files: &[(&str, &str)]) -> TempDir {
    let dir = tempfile::tempdir().unwrap();
    for (name, content) in files {
        fs::write(dir.path().join(name), content).unwrap();
    }
    dir
}

/// Makes an environment.
pub(super) fn environment(variables: &[(&str, &str)]) -> Environment {
    variables
        .iter()
        .map(|(name, value)| ((*name).to_owned(), (*value).to_owned()))
        .collect()
}

/// Returns the message of an error, with each path relative to `dir`.
fn message(error: &Error, dir: &TempDir) -> String {
    error.to_string().replace(&format!("{}/", dir.path().display()), "")
}

/// Reads the config in `dir` with the overrides. The error is its message.
fn load_from(dir: &TempDir, variables: &[(&str, &str)], flags: &[&str]) -> Result<Config, String> {
    let flags: Vec<Override> = flags.iter().map(|flag| Override::from_flag(flag).unwrap()).collect();
    Layers::read(dir.path())
        .and_then(|layers| layers.finalize(&environment(variables), &flags))
        .map_err(|error| message(&error, dir))
}

/// Loads the config of a folder with these files and overrides.
pub(super) fn load(files: &[(&str, &str)], variables: &[(&str, &str)], flags: &[&str]) -> Result<Config, String> {
    load_from(&folder(files), variables, flags)
}

/// Loads a main file alone.
pub(super) fn load_main(main: &str) -> Result<Config, String> {
    load(&[(".shipnotes.toml", main)], &[], &[])
}

/// Returns the gate that a main file fails at and the problems, without the name of the file.
pub(super) fn problems_in_main(main: &str) -> (Gate, Vec<String>) {
    let dir = folder(&[(".shipnotes.toml", main)]);
    let result = Layers::read(dir.path()).and_then(|layers| layers.finalize(&Environment::new(), &[]));
    let Err(Error::Invalid { gate, problems }) = result else {
        panic!("the config must not be valid: {main}");
    };
    let prefix = format!("{}/.shipnotes.toml ", dir.path().display());
    let problems = problems.iter().map(|problem| problem.to_string().replace(&prefix, ""));
    (gate, problems.collect())
}

#[test]
fn the_default_alone_is_valid_and_has_no_opinion() {
    let config = load(&[], &[], &[]).unwrap();

    assert_eq!(config.env_files, [".env"]);
    assert_eq!(config.groups, []);
    assert!(config.routing.is_empty());
    assert_eq!(config.preprocessors, []);
    assert_eq!(config.fail_on, []);
    assert!(!config.jira.enabled);
    assert_eq!(config.jira.commit_subject_regex.unwrap().as_str(), "^[a-z]+-[0-9]+");
    assert_eq!(config.git, Git::default());
    assert_eq!(config.github, Github::default());
    assert!(config.markdown.template.contains("\n## Changelog\n"));
}

/// Turns each example in a config on: a line that starts with `#` and no space.
fn with_examples(config: &str) -> String {
    let is_example = |rest: &&str| rest.starts_with(|first: char| first.is_ascii_lowercase() || first == '[');
    config
        .lines()
        .map(|line| line.strip_prefix('#').filter(is_example).unwrap_or(line))
        .collect::<Vec<_>>()
        .join("\n")
}

#[test]
fn every_example_in_the_default_config_is_valid() {
    let config = load(
        &[(".shipnotes.toml", &with_examples(DEFAULT))],
        &[("JIRA_EMAIL", "me@acme.com"), ("JIRA_API_TOKEN", "s3cret")],
        &["--jira.enabled=true"],
    )
    .unwrap();

    assert_eq!(config.routing.len(), 4);
    assert_eq!(config.git.last_ref.as_deref(), Some("v1.0.0"));
}

#[test]
fn the_default_config_documents_every_key() {
    let tree = Node::parse(&with_examples(DEFAULT), |line| Source::Default { line }).unwrap();

    for key in schema::keys().keys() {
        assert!(tree.at(key).is_some(), "{key} is not in templates/default.toml");
    }
}

/// Returns the name and text of each config that `shipnotes init` can write, and of the one of this repository.
fn shipped_configs() -> Vec<(String, String)> {
    let root = Path::new(env!("CARGO_MANIFEST_DIR"));
    let templates = fs::read_dir(root.join("templates")).unwrap();
    let configs: Vec<_> = templates
        .map(|entry| entry.unwrap().path())
        .filter(|path| path.extension().is_some_and(|extension| extension == "toml") && !path.ends_with("default.toml"))
        .chain([root.join(".shipnotes.toml")])
        .map(|path| (path.display().to_string(), fs::read_to_string(path).unwrap()))
        .collect();
    assert_eq!(configs.len(), 5);
    configs
}

#[test]
fn every_shipped_config_passes_all_gates_with_its_examples_off_and_on() {
    let credentials = [
        ("SHIPNOTES_JIRA_EMAIL", "me@acme.com"),
        ("SHIPNOTES_JIRA_TOKEN", "s3cret"),
        ("JIRA_EMAIL", "me@acme.com"),
        ("JIRA_API_TOKEN", "s3cret"),
        ("HOME", "/nonexistent"),
        ("USERPROFILE", "/nonexistent"),
    ];
    for (name, text) in shipped_configs() {
        for text in [with_examples(&text), text] {
            let result = load(&[(".shipnotes.toml", &text)], &credentials, &[]);
            assert!(result.is_ok(), "{name}: {}", result.unwrap_err());
        }
    }
}

#[test]
fn a_shipped_config_repeats_no_default() {
    // A repeated value would stay when a new version changes the default.
    let parse = |text: &str| Node::parse(text, |_| Source::Default { line: 1 }).unwrap();
    let defaults = parse(DEFAULT);
    for (name, text) in shipped_configs() {
        let config = parse(&text);
        for key in schema::keys().keys() {
            let value = config.at(key);
            assert!(value.is_none() || value != defaults.at(key), "{name} repeats {key}");
        }
    }
}

#[test]
fn the_main_file_fills_the_typed_config() {
    let config = load_main(
        r#"
            env_files = []
            preprocessors = ["github_markdown_links"]
            fail_on = ["ungrouped", "missing_tickets"]
            [[groups]]
            name = "Fixes"
            description = "Bug fixes"
            [[groups]]
            name = "Outside"
            [jira]
            enabled = true
            base_url = "https://acme.atlassian.net"
            email = "me@acme.com"
            token = "s3cret"
            commit_body_regex = '/refs [A-Z]+-[0-9]+/'
            projects = [{ FE = "Frontend" }, { AB = "Alpha" }]
            fields = [{ flagged = "customfield_10002" }]
            filter.jql = "fixVersion = 1"
            [git]
            remote = "origin"
            last_ref = "v1.2.0"
            shipped_ref = "origin/main"
            [github]
            repo = "acme/widgets"
            [markdown]
            template = "x"
        "#,
    )
    .unwrap();

    assert_eq!(config.env_files, [""; 0]);
    assert_eq!(config.preprocessors, [Preprocessor::GithubMarkdownLinks]);
    assert_eq!(config.fail_on, [FailCheck::Ungrouped, FailCheck::MissingTickets]);
    let group = |name: &str, description: Option<&str>| Group {
        name: name.to_owned(),
        description: description.map(str::to_owned),
    };
    assert_eq!(
        config.groups,
        [group("Fixes", Some("Bug fixes")), group("Outside", None)]
    );
    let jira = &config.jira;
    assert_eq!(jira.commit_body_regex.as_ref().unwrap().as_str(), "refs [A-Z]+-[0-9]+");
    let projects: Vec<_> = jira
        .projects
        .iter()
        .map(|it| (it.key.as_str(), it.name.as_str()))
        .collect();
    assert_eq!(projects, [("FE", "Frontend"), ("AB", "Alpha")]);
    assert_eq!(
        (jira.fields[0].alias.as_str(), jira.fields[0].field.as_str()),
        ("flagged", "customfield_10002")
    );
    assert_eq!(jira.filter.jql.as_deref(), Some("fixVersion = 1"));
    let connection = jira.connection().unwrap();
    assert_eq!(connection.base_url, "https://acme.atlassian.net");
    assert_eq!(connection.email, "me@acme.com");
    assert_eq!(connection.token.expose(), "s3cret");
    assert_eq!(config.git.remote.as_deref(), Some("origin"));
    assert_eq!(config.git.last_ref.as_deref(), Some("v1.2.0"));
    assert_eq!(config.git.shipped_ref.as_deref(), Some("origin/main"));
    assert_eq!(config.github.repo.as_deref(), Some("acme/widgets"));
    assert_eq!(config.markdown.template, "x");
}

#[test]
fn the_token_is_not_in_the_debug_output() {
    let config = load_main(JIRA).unwrap();

    let debug = format!("{config:?} {:?}", config.jira.connection());
    assert!(debug.contains("[hidden]"));
    assert!(!debug.contains("s3cret"));
}

#[test]
fn there_is_no_connection_when_jira_is_off() {
    let config = load(&[(".shipnotes.toml", JIRA)], &[], &["--jira.enabled=false"]).unwrap();

    assert!(config.jira.connection().is_none());
}

#[test]
fn the_local_file_replaces_values_key_by_key_and_lists_whole() {
    let main = r#"
        git.remote = "origin"
        github.repo = "a/b"
        [[routing]]
        subject = '/^feat/'
        actions = [{ add_group = "Features" }]
        [[routing]]
        subject = '/^fix/'
        actions = ["break"]
    "#;
    let local = r#"
        git.last_ref = "v1"
        github.repo = "c/d"
        [[routing]]
        subject = '/^chore/'
        actions = ["skip"]
    "#;

    let config = load(&[(".shipnotes.toml", main), (".shipnotes.local.toml", local)], &[], &[]).unwrap();

    assert_eq!(config.git.remote.as_deref(), Some("origin"));
    assert_eq!(config.git.last_ref.as_deref(), Some("v1"));
    assert_eq!(config.github.repo.as_deref(), Some("c/d"));
    assert_eq!(config.routing.len(), 1);
    let chore = Commit {
        subject: "chore: x",
        ..Commit::default()
    };
    assert!(config.routing[0].when.holds(&chore));
}

#[test]
fn an_empty_table_or_file_changes_nothing() {
    for main in ["", "# nothing yet\n", "[markdown]\n# template = ''\n[jira]\n"] {
        let config = load_main(main).unwrap();

        assert_ne!(config.markdown.template, "");
        assert!(config.jira.commit_subject_regex.is_some());
    }
}

#[test]
fn an_empty_string_clears_a_value_of_a_lower_layer() {
    let main = "[jira]\ncommit_subject_regex = ''\nbase_url = ''\nfilter.jql = ''\n[git]\nremote = ''";

    let config = load_main(main).unwrap();

    assert!(config.jira.commit_subject_regex.is_none());
    assert_eq!(config.jira.base_url, None);
    assert_eq!(config.jira.filter.jql, None);
    assert_eq!(config.git.remote, None);
}

#[test]
fn the_local_file_works_without_a_main_file() {
    let dir = folder(&[(".shipnotes.local.toml", "git.remote = 'upstream'")]);

    assert!(!Layers::read(dir.path()).ok().unwrap().has_main_file);
    let config = load_from(&dir, &[], &[]).unwrap();
    assert_eq!(config.git.remote.as_deref(), Some("upstream"));
}

#[test]
fn a_main_file_is_noticed() {
    let dir = folder(&[(".shipnotes.toml", "")]);

    assert!(Layers::read(dir.path()).ok().unwrap().has_main_file);
}

#[test]
fn a_yaml_config_without_its_toml_file_is_an_error() {
    // No template is for the local file, so its message does not name `shipnotes init`.
    let main = ".shipnotes.toml, or start from a template with `shipnotes init <template>`";
    for (yaml, wanted) in [
        (".shipnotes.yml", main),
        (".shipnotes.yaml", main),
        (".shipnotes.local.yml", ".shipnotes.local.toml"),
        (".shipnotes.local.yaml", ".shipnotes.local.toml"),
    ] {
        let error = load(&[(yaml, "groups: []")], &[], &[]).unwrap_err();

        assert_eq!(
            error,
            format!(
                "{yaml} is a config of shipnotes 1, which this version cannot read. Write it again as TOML in \
                {wanted}"
            )
        );
    }
}

#[test]
fn a_yaml_config_beside_its_toml_file_is_ignored() {
    let files = [
        (".shipnotes.toml", "git.remote = 'origin'"),
        (".shipnotes.yml", "groups: []"),
    ];

    assert!(load(&files, &[], &[]).is_ok());
}

#[test]
fn a_config_file_that_cannot_be_read_is_an_error() {
    let dir = folder(&[]);
    fs::create_dir(dir.path().join(".shipnotes.toml")).unwrap();

    let error = load_from(&dir, &[], &[]).unwrap_err();

    assert!(error.starts_with("could not read .shipnotes.toml: "), "{error}");
}

/// Without the error, the run would use the defaults alone.
#[cfg(unix)]
#[test]
fn a_folder_that_cannot_be_read_is_an_error() {
    use std::os::unix::fs::PermissionsExt as _;

    let dir = folder(&[(".shipnotes.toml", "")]);
    let set_mode = |mode| fs::set_permissions(dir.path(), fs::Permissions::from_mode(mode)).unwrap();
    set_mode(0o000);
    let result = load_from(&dir, &[], &[]);
    set_mode(0o700);

    let error = result.unwrap_err();
    assert!(error.starts_with("could not read .shipnotes.toml: "), "{error}");
}

#[test]
fn each_gate_names_the_layer_that_has_the_problem() {
    let local = "[jira]\nenabled = 'maybe'";
    let cases = [
        (
            load(&[(".shipnotes.toml", local), (".shipnotes.local.toml", "")], &[], &[]),
            "the config is not valid (.shipnotes.toml over the built-in default):\n  \
            .shipnotes.toml line 2: jira.enabled: must be true or false, without quotes",
        ),
        (
            load(&[(".shipnotes.toml", ""), (".shipnotes.local.toml", local)], &[], &[]),
            "the config is not valid (with .shipnotes.local.toml):\n  \
            .shipnotes.local.toml line 2: jira.enabled: must be true or false, without quotes",
        ),
        (
            load(&[], &[("SHIPNOTES_JIRA_ENABLED", "maybe")], &["--groups=x"]),
            "the config is not valid (with the environment variables and the flags):\n  \
            variable SHIPNOTES_JIRA_ENABLED: jira.enabled: must be true or false\n  \
            flag --groups=: groups: must be a JSON array, such as [\"a\", \"b\"]",
        ),
    ];
    for (result, expected) in cases {
        assert_eq!(result.unwrap_err(), expected);
    }
}

#[test]
fn the_problems_of_the_main_file_come_before_those_of_the_local_file() {
    let main = "\n[[routing]]\nticket_title = '/x/'\nactions = ['skip']";
    let local = "preprocessors = ['jira_markdown_links']";

    let error = load(&[(".shipnotes.toml", main), (".shipnotes.local.toml", local)], &[], &[]).unwrap_err();

    let places: Vec<_> = error
        .lines()
        .skip(1)
        .map(|line| line.trim().split(':').next().unwrap())
        .collect();
    assert_eq!(places, [".shipnotes.toml line 3", ".shipnotes.local.toml line 1"]);
}

#[test]
fn syntax_errors_are_in_the_order_of_the_lines() {
    let (_, problems) = problems_in_main("a = 1\nb = \"open\nend\"\nc = 1");

    let lines: Vec<_> = problems
        .iter()
        .map(|problem| problem.split(':').next().unwrap())
        .collect();
    assert!(lines.len() > 1);
    assert!(lines.is_sorted(), "{lines:?}");
}

#[test]
fn a_problem_in_the_default_names_it() {
    let problem = Problem {
        source: Source::Default { line: 3 },
        key: "jira.enabled".to_owned(),
        message: "x".to_owned(),
    };

    assert_eq!(
        problem.to_string(),
        "built-in default (default.toml line 3): jira.enabled: x"
    );
}

#[test]
fn an_error_has_its_reason_in_the_message_and_not_as_a_source() {
    let dir = folder(&[]);
    fs::create_dir(dir.path().join(".shipnotes.toml")).unwrap();

    assert!(Layers::read(dir.path()).err().unwrap().source().is_none());
}

#[test]
fn every_syntax_error_is_reported_with_its_line_and_without_the_text() {
    let (gate, problems) = problems_in_main("token = s3cret\ngit = {}\n\ngit = {}\n");

    assert_eq!(gate, Gate::Main);
    assert_eq!(problems.len(), 2);
    assert!(problems[0].starts_with("line 1: not valid TOML: string values must be quoted"));
    assert_eq!(problems[1], "line 4: not valid TOML: duplicate key");
    assert!(!problems.concat().contains("s3cret"));

    let error = load(&[(".shipnotes.local.toml", "a = [")], &[], &[]).unwrap_err();
    assert!(error.contains("(with .shipnotes.local.toml):\n  .shipnotes.local.toml line 1: not valid TOML"));
}

#[test]
fn a_token_in_the_committed_file_gives_a_warning() {
    let cases = [
        ("[jira]\ntoken = 'abc'", "", true),
        ("[jira]\ntoken = ''", "", false),
        ("[jira]\ntoken = '${JIRA_API_TOKEN}'", "", false),
        ("groups = []", "", false),
        ("", "[jira]\ntoken = 'abc'", false),
    ];
    for (main, local, expected) in cases {
        let dir = folder(&[(".shipnotes.toml", main), (".shipnotes.local.toml", local)]);

        let warning = Layers::read(dir.path()).ok().unwrap().committed_token_warning;

        assert_eq!(warning.is_some(), expected, "{main} {local}");
        if let Some(warning) = warning {
            assert!(warning.contains(".shipnotes.toml: jira.token is a plain value in a committed file"));
            assert!(warning.contains("as ${NAME},"));
            assert!(!warning.contains("abc"));
        }
    }
}

#[test]
fn the_token_can_come_from_the_local_file() {
    let main = JIRA.replace("token", "#token");
    let files = [
        (".shipnotes.toml", main.as_str()),
        (".shipnotes.local.toml", "jira.token = 'mine'"),
    ];

    let config = load(&files, &[], &[]).unwrap();

    assert_eq!(config.jira.token.unwrap().expose(), "mine");
}

#[test]
fn a_flag_wins_over_a_variable_and_a_variable_over_a_file() {
    let files = [(".shipnotes.toml", "[jira]\nfilter.jql = 'A'")];
    let variables = [("SHIPNOTES_JIRA_FILTER_JQL", "B")];
    let jql = |variables, flags| load(&files, variables, flags).unwrap().jira.filter.jql.unwrap();

    assert_eq!(jql(&[], &[]), "A");
    assert_eq!(jql(&variables, &[]), "B");
    assert_eq!(jql(&variables, &["--jira.filter.jql=C"]), "C");
    assert_eq!(jql(&variables, &["--jira.filter.jql=C", "--jira.filter.jql=D"]), "D");
}

#[test]
fn a_shipnotes_variable_can_be_in_an_env_file() {
    let dir = folder(&[(".env", "SHIPNOTES_GIT_REMOTE=file\nSHIPNOTES_GIT_LAST_REF=v1")]);

    let config = load_from(&dir, &[("SHIPNOTES_GIT_REMOTE", "real")], &[]).unwrap();

    assert_eq!(config.git.remote.as_deref(), Some("real"));
    assert_eq!(config.git.last_ref.as_deref(), Some("v1"));
}

#[test]
fn env_files_can_be_set_in_every_layer() {
    let cases: [(&str, &[&str], Option<&str>); 6] = [
        ("", &[], Some(".env")),
        ("env_files = ['.env.ci', '.env']", &[], Some(".env.ci")),
        ("env_files = []", &[], None),
        ("", &[r#"--env_files=[".env.ci"]"#], Some(".env.ci")),
        ("", &[r#"--env_files^=[".env.ci"]"#], Some(".env.ci")),
        ("", &[r#"--env_files+=[".env.ci"]"#], Some(".env")),
    ];
    for (main, flags, expected) in cases {
        let files = [
            (".shipnotes.toml", main),
            (".env", "SHIPNOTES_GIT_REMOTE=.env"),
            (".env.ci", "SHIPNOTES_GIT_REMOTE=.env.ci"),
        ];

        let config = load(&files, &[], flags).unwrap();

        assert_eq!(config.git.remote.as_deref(), expected, "{main} {flags:?}");
    }
}

#[test]
fn a_reference_takes_the_value_of_its_variable() {
    let main = JIRA
        .replace("me@acme.com", "$JIRA_USER")
        .replace("s3cret", "${JIRA_API_TOKEN}")
        + "filter.jql = 'project = $NOT_A_REFERENCE and x'";
    let files = [(".shipnotes.toml", main.as_str()), (".env", "JIRA_API_TOKEN=from-file")];

    let config = load(&files, &[("JIRA_USER", "you@acme.com")], &[]).unwrap();

    assert_eq!(config.jira.email.as_deref(), Some("you@acme.com"));
    assert_eq!(config.jira.token.unwrap().expose(), "from-file");
    assert_eq!(
        config.jira.filter.jql.as_deref(),
        Some("project = $NOT_A_REFERENCE and x")
    );
}

#[test]
fn a_reference_works_inside_a_list() {
    let files = [(".shipnotes.toml", "groups = [{ name = '${TEAM}' }]")];

    let config = load(&files, &[("TEAM", "Frontend")], &[]).unwrap();

    assert_eq!(config.groups[0].name, "Frontend");
}

#[test]
fn a_reference_to_a_variable_that_is_not_set_is_a_problem() {
    let (gate, problems) = problems_in_main("[jira]\ntoken = '${NOT_SET}'\n[git]\nremote = 'a'");

    assert_eq!(gate, Gate::Overrides);
    assert_eq!(
        problems,
        ["line 2: jira.token: refers to $NOT_SET, which is not set in the environment or in an env file"]
    );
}

#[test]
fn a_reference_in_env_files_is_a_problem_in_every_layer() {
    let expected = "env_files[0]: must be a path. A reference does not work here, because these files are read first";

    let (gate, problems) = problems_in_main("env_files = ['${HOME}']");
    assert_eq!((gate, problems), (Gate::Main, vec![format!("line 1: {expected}")]));

    let error = load(&[], &[("F", ".env")], &[r#"--env_files=["$F"]"#]).unwrap_err();
    assert!(
        error.ends_with(&format!("\n  flag --env_files=: {expected}")),
        "{error}"
    );
}

#[test]
fn the_source_of_a_jira_field_is_its_line_or_its_override() {
    let config = load(
        &[(".shipnotes.toml", "[jira]\nfields = [\n  { flagged = 'Flagged' },\n]")],
        &[],
        &[r#"--jira.fields+=[{"team": "customfield_1"}]"#],
    )
    .unwrap();

    let sources: Vec<_> = config
        .jira
        .fields
        .iter()
        .map(|field| field.source.to_string())
        .collect();
    assert!(sources[0].ends_with(".shipnotes.toml line 3"));
    assert_eq!(sources[1], "flag --jira.fields+=");
}

#[test]
fn each_gate_checks_the_template_and_names_its_source_and_the_line_in_it() {
    let main = "\n[markdown]\ntemplate = '''\n# Notes\n{% for commit_hash in commits_order %}\n'''";
    let expected = "markdown.template: template line 2: syntax error: unexpected end of input, expected end of block";
    let cases = [
        (
            load(&[(".shipnotes.toml", main)], &[], &[]),
            "(.shipnotes.toml over the built-in default):\n  .shipnotes.toml line 3",
        ),
        (
            load(&[(".shipnotes.local.toml", main)], &[], &[]),
            "(with .shipnotes.local.toml):\n  .shipnotes.local.toml line 3",
        ),
        (
            load(
                &[],
                &[(
                    "SHIPNOTES_MARKDOWN_TEMPLATE",
                    "\n{% for commit_hash in commits_order %}",
                )],
                &[],
            ),
            "(with the environment variables and the flags):\n  variable SHIPNOTES_MARKDOWN_TEMPLATE",
        ),
    ];
    for (result, place) in cases {
        assert_eq!(
            result.unwrap_err(),
            format!("the config is not valid {place}: {expected}")
        );
    }
}

#[test]
fn an_empty_template_in_a_flag_is_a_problem() {
    let error = load(&[], &[], &["--markdown.template="]).unwrap_err();

    assert!(
        error.contains("\n  flag --markdown.template=: markdown.template: must not be empty"),
        "{error}"
    );
}

#[test]
fn a_go_template_is_a_problem_of_the_config() {
    let error = load_main("markdown.template = '{{ .commits }}'").unwrap_err();

    assert!(
        error.contains("line 1: markdown.template: template line 1: "),
        "{error}"
    );
    assert!(error.contains("shipnotes 2 uses minijinja"), "{error}");
}
