//! The files, the layers and the gates, from the config folder to the typed config.

use std::error::Error as _;

use tempfile::TempDir;

use super::*;
use crate::routing::Commit;

/// A Jira that is on and has everything it needs.
pub(super) const JIRA: &str = "
jira:
  enabled: true
  base_url: https://acme.atlassian.net
  email: me@acme.com
  token: s3cret
";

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
    load(&[(".shipnotes.yml", main)], &[], &[])
}

/// Returns the gate that a main file fails at and the problems, without the name of the file.
pub(super) fn problems_in_main(main: &str) -> (Gate, Vec<String>) {
    let dir = folder(&[(".shipnotes.yml", main)]);
    let result = Layers::read(dir.path()).and_then(|layers| layers.finalize(&Environment::new(), &[]));
    let Err(Error::Invalid { gate, problems }) = result else {
        panic!("the config must not be valid: {main}");
    };
    let prefix = format!("{}/.shipnotes.yml ", dir.path().display());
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

/// Turns each example in a config on. It starts at a line with `#` and no space, and goes on in the lines below it
/// that have more than one space after the `#`, or nothing.
fn with_examples(config: &str) -> String {
    let mut is_example = false;
    let turn_on = |line: &str| {
        let text = line.trim_start();
        let indentation = line.strip_suffix(text).unwrap();
        let example = text.strip_prefix('#').filter(|rest| {
            rest.starts_with(|first: char| first.is_ascii_lowercase())
                || is_example && (rest.is_empty() || rest.starts_with("  "))
        });
        is_example = example.is_some();
        example.map_or_else(|| line.to_owned(), |rest| format!("{indentation}{rest}"))
    };
    config.lines().map(turn_on).collect::<Vec<_>>().join("\n")
}

#[test]
fn every_example_in_the_default_config_is_valid() {
    let config = load(
        &[(".shipnotes.yml", &with_examples(DEFAULT))],
        &[("JIRA_EMAIL", "me@acme.com"), ("JIRA_API_TOKEN", "s3cret")],
        &["--jira.enabled=true"],
    )
    .unwrap();

    assert_eq!(config.routing.len(), 4);
    assert_eq!(config.git.last_ref.as_deref(), Some("v1.0.0"));
}

/// Parses a text without syntax errors.
fn parse_text(text: &str) -> Node {
    Node::parse(text, |line| Source::Default { line }, &mut Vec::new()).unwrap()
}

#[test]
fn the_default_config_documents_every_key() {
    let tree = parse_text(&with_examples(DEFAULT));

    for key in schema::keys().keys() {
        assert!(tree.at(key).is_some(), "{key} is not in templates/default.yml");
    }
}

/// Returns the name and text of each config that `shipnotes init` can write, and of the one of this repository.
fn shipped_configs() -> Vec<(String, String)> {
    let root = Path::new(env!("CARGO_MANIFEST_DIR"));
    let templates = fs::read_dir(root.join("templates")).unwrap();
    let configs: Vec<_> = templates
        .map(|entry| entry.unwrap().path())
        .filter(|path| path.extension().is_some_and(|extension| extension == "yml") && !path.ends_with("default.yml"))
        .chain([root.join(".shipnotes.yml")])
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
            let result = load(&[(".shipnotes.yml", &text)], &credentials, &[]);
            assert!(result.is_ok(), "{name}: {}", result.unwrap_err());
        }
    }
}

#[test]
fn a_shipped_config_repeats_no_default() {
    // A repeated value would stay when a new version changes the default.
    // Without the lines, which are not the same.
    let parse = |text: &str| schema::to_json(&parse_text(text));
    let defaults = parse(DEFAULT);
    for (name, text) in shipped_configs() {
        let config = parse(&text);
        for key in schema::keys().keys() {
            let pointer = format!("/{}", key.replace('.', "/"));
            let value = config.pointer(&pointer);
            assert!(
                value.is_none() || value != defaults.pointer(&pointer),
                "{name} repeats {key}"
            );
        }
    }
}

#[test]
fn the_main_file_fills_the_typed_config() {
    let config = load_main(
        r#"
            env_files: []
            preprocessors: [github_markdown_links]
            fail_on:
              - ungrouped
              - missing_tickets
            groups:
              - name: Fixes
                description: Bug fixes
              - name: "Outside"
            jira:
              enabled: true
              base_url: https://acme.atlassian.net
              email: me@acme.com
              token: s3cret
              commit_body_regex: /refs [A-Z]+-[0-9]+/
              projects:
                - FE: Frontend
                - AB: 'Alpha'
              fields:
                - flagged: customfield_10002
              filter:
                jql: fixVersion = 1
            git:
              remote: origin
              last_ref: v1.2.0
              shipped_ref: origin/main
            github:
              repo: acme/widgets
            markdown:
              template: x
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
    let config = load(&[(".shipnotes.yml", JIRA)], &[], &["--jira.enabled=false"]).unwrap();

    assert!(config.jira.connection().is_none());
}

#[test]
fn the_local_file_replaces_values_key_by_key_and_lists_whole() {
    let main = "
        git: {remote: origin}
        github: {repo: a/b}
        routing:
          - subject: /^feat/
            actions: [{add_group: Features}]
          - subject: /^fix/
            actions: [break]
    ";
    let local = "
        git: {last_ref: v1}
        github: {repo: c/d}
        routing:
          - subject: /^chore/
            actions: [skip]
    ";

    let config = load(&[(".shipnotes.yml", main), (".shipnotes.local.yml", local)], &[], &[]).unwrap();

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
fn an_empty_section_or_file_changes_nothing() {
    for main in [
        "",
        "# nothing yet\n",
        "---\n",
        "{}",
        "~",
        "markdown:\n  # template: ''\njira:\n",
        "markdown: {}\njira: null",
    ] {
        let config = load_main(main).unwrap();

        assert_ne!(config.markdown.template, "");
        assert!(config.jira.commit_subject_regex.is_some());
    }
}

#[test]
fn the_schema_allows_a_section_with_every_key_in_a_comment() {
    // An editor would mark such a section in the files that `init` writes.
    let schema = schema().unwrap();

    for section in ["jira", "jira/properties/filter", "git", "github", "markdown"] {
        let kind = schema.pointer(&format!("/properties/{section}/type")).unwrap();
        assert_eq!(*kind, serde_json::json!(["object", "null"]), "{section}");
    }
}

#[test]
fn an_empty_string_or_a_null_clears_a_value_of_a_lower_layer() {
    for empty in ["''", "\"\"", "", "~", "null", "Null", "NULL"] {
        let main = "jira: {base_url: x, filter: {jql: x}}\ngit: {remote: x}";
        let local = format!(
            "jira:\n  commit_subject_regex: {empty}\n  base_url: {empty}\n  filter:\n    jql: {empty}\n\
            git:\n  remote: {empty}"
        );

        let config = load(&[(".shipnotes.yml", main), (".shipnotes.local.yml", &local)], &[], &[]).unwrap();

        assert!(config.jira.commit_subject_regex.is_none(), "{empty}");
        assert_eq!(config.jira.base_url, None);
        assert_eq!(config.jira.filter.jql, None);
        assert_eq!(config.git.remote, None);
    }
}

#[test]
fn a_null_clears_a_list_or_a_bool_of_a_lower_layer() {
    let main = format!("env_files: [.env]\ngroups: [{{name: A}}]{JIRA}");
    let local = "env_files:\ngroups: ~\njira: {enabled: }";

    let config = load(&[(".shipnotes.yml", &main), (".shipnotes.local.yml", local)], &[], &[]).unwrap();

    assert_eq!(config.env_files, [""; 0]);
    assert_eq!(config.groups, []);
    assert!(!config.jira.enabled);
    assert_eq!(config.jira.token.unwrap().expose(), "s3cret");
}

#[test]
fn a_null_does_not_clear_what_must_be_there() {
    for (main, problem) in [
        ("markdown: {template: ~}", "markdown.template: must not be empty"),
        ("groups: [{name: }]", "groups[0].name: is required"),
        ("routing: [{actions: }]", "routing[0].actions: is required"),
        ("routing: [{actions: [~]}]", "routing[0].actions: is required"),
        (
            "jira: {projects: [{FE: }]}",
            "jira.projects[0]: must be a map with one entry",
        ),
        // Without its condition, the rule would match every commit.
        (
            "routing: [{subject: , actions: [skip]}]",
            "routing[0].subject: must be one regex",
        ),
        (
            "routing: [{already_shipped: ~, actions: [skip]}]",
            "routing[0].already_shipped: must be true or false",
        ),
        ("routing: [{or: ~, actions: [skip]}]", "routing[0].or: must be a list"),
        (
            "routing: [{or: [~], actions: [skip]}]",
            "routing[0].or[0]: must be a map",
        ),
        ("routing: [{not: ~, actions: [skip]}]", "routing[0].not: must be a map"),
        ("nope: ~", "nope: unknown key"),
    ] {
        let (gate, problems) = problems_in_main(main);
        assert_eq!((gate, problems.len()), (Gate::Main, 1), "{main}");
        assert!(problems[0].starts_with(&format!("line 1: {problem}")), "{problems:?}");
    }
}

#[test]
fn a_list_item_in_a_comment_is_skipped() {
    let config = load_main("env_files:\n  - # .env.local\n  - .env\ngroups: [~]\nfail_on:\n  - # ungrouped").unwrap();

    assert_eq!(config.env_files, [".env"]);
    assert_eq!(config.groups, []);
    assert_eq!(config.fail_on, []);
}

#[test]
fn the_local_file_works_without_a_main_file() {
    let dir = folder(&[(".shipnotes.local.yml", "git: {remote: upstream}")]);

    assert!(!Layers::read(dir.path()).ok().unwrap().has_main_file);
    let config = load_from(&dir, &[], &[]).unwrap();
    assert_eq!(config.git.remote.as_deref(), Some("upstream"));
}

#[test]
fn a_main_file_is_noticed() {
    let dir = folder(&[(".shipnotes.yml", "")]);

    assert!(Layers::read(dir.path()).ok().unwrap().has_main_file);
}

#[test]
fn both_files_can_end_in_yaml() {
    let files = [
        (".shipnotes.yaml", "github: {repo: acme/widgets}"),
        (".shipnotes.local.yaml", "git: {remote: upstream}"),
    ];

    let config = load(&files, &[], &[]).unwrap();

    assert_eq!(config.github.repo.as_deref(), Some("acme/widgets"));
    assert_eq!(config.git.remote.as_deref(), Some("upstream"));
}

#[test]
fn a_file_with_both_endings_is_an_error() {
    for name in [".shipnotes", ".shipnotes.local"] {
        let (first, second) = (format!("{name}.yml"), format!("{name}.yaml"));

        let error = load(&[(&first, ""), (&second, "")], &[], &[]).unwrap_err();

        assert_eq!(error, format!("both {first} and {second} exist. Keep only one of them"));
    }
}

#[test]
fn a_config_file_that_cannot_be_read_is_an_error() {
    let dir = folder(&[]);
    fs::create_dir(dir.path().join(".shipnotes.yml")).unwrap();

    let error = load_from(&dir, &[], &[]).unwrap_err();

    assert!(error.starts_with("could not read .shipnotes.yml: "), "{error}");
}

/// Without the error, the run would use the defaults alone.
#[cfg(unix)]
#[test]
fn a_folder_that_cannot_be_read_is_an_error() {
    use std::os::unix::fs::PermissionsExt as _;

    let dir = folder(&[(".shipnotes.yml", "")]);
    let set_mode = |mode| fs::set_permissions(dir.path(), fs::Permissions::from_mode(mode)).unwrap();
    set_mode(0o000);
    let result = load_from(&dir, &[], &[]);
    set_mode(0o700);

    let error = result.unwrap_err();
    assert!(error.starts_with("could not read .shipnotes.yml: "), "{error}");
}

#[test]
fn each_gate_names_the_layer_that_has_the_problem() {
    let local = "jira:\n  enabled: maybe";
    let cases = [
        (
            load(&[(".shipnotes.yml", local), (".shipnotes.local.yml", "")], &[], &[]),
            "the config is not valid (.shipnotes.yml over the built-in default):\n  \
            .shipnotes.yml line 2: jira.enabled: must be true or false, without quotes",
        ),
        (
            load(&[(".shipnotes.yml", ""), (".shipnotes.local.yml", local)], &[], &[]),
            "the config is not valid (with .shipnotes.local.yml):\n  \
            .shipnotes.local.yml line 2: jira.enabled: must be true or false, without quotes",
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
    let main = "\nrouting:\n  - ticket_title: /x/\n    actions: [skip]";
    let local = "preprocessors: [jira_markdown_links]";

    let error = load(&[(".shipnotes.yml", main), (".shipnotes.local.yml", local)], &[], &[]).unwrap_err();

    let places: Vec<_> = error
        .lines()
        .skip(1)
        .map(|line| line.trim().split(':').next().unwrap())
        .collect();
    assert_eq!(places, [".shipnotes.yml line 3", ".shipnotes.local.yml line 1"]);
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
        "built-in default (default.yml line 3): jira.enabled: x"
    );
}

#[test]
fn an_error_has_its_reason_in_the_message_and_not_as_a_source() {
    let dir = folder(&[]);
    fs::create_dir(dir.path().join(".shipnotes.yml")).unwrap();

    assert!(Layers::read(dir.path()).err().unwrap().source().is_none());
}

#[test]
fn a_syntax_error_has_its_line_and_a_hint_and_not_the_text() {
    let (gate, problems) = problems_in_main("jira:\n  token: s3cret: x\n");

    assert_eq!(gate, Gate::Main);
    assert_eq!(
        problems,
        [
            "line 2: not valid YAML: mapping values are not allowed in this context. Check the indentation, and \
            put a regex or a text with special characters in single quotes"
        ]
    );

    let error = load(&[(".shipnotes.local.yml", "jira: [s3cret\n")], &[], &[]).unwrap_err();
    assert!(
        error.contains("(with .shipnotes.local.yml):\n  .shipnotes.local.yml line 2: not valid YAML"),
        "{error}"
    );
}

#[test]
fn a_repeated_key_is_reported_with_every_other_problem() {
    let main = "\
jira:
  token: s3cret
  token: s3cret
  enabled: maybe
routing:
  - or:
      - subject: /a/
        subject: /b/
    actions: [skip]
    actions: [skip]
jira: {}
";
    let dir = folder(&[(".shipnotes.yml", main)]);

    let error = load_from(&dir, &[], &[]).unwrap_err();

    let repeated = |line, key, first| {
        format!(
            ".shipnotes.yml line {line}: {key}: already set at .shipnotes.yml line {first}. Keep one of them. In a \
            rule, `or` joins conditions of one kind"
        )
    };
    let problems: Vec<_> = error.lines().skip(1).map(str::trim).collect();
    assert_eq!(
        problems,
        [
            repeated(3, "jira.token", 2),
            ".shipnotes.yml line 4: jira.enabled: must be true or false, without quotes".to_owned(),
            repeated(8, "routing[0].or[0].subject", 7),
            repeated(10, "routing[0].actions", 9),
            repeated(11, "jira", 1),
        ]
    );

    let error = load(&[(".shipnotes.local.yml", "git: {remote: a, remote: b}")], &[], &[]).unwrap_err();
    assert!(error.contains("(with .shipnotes.local.yml):\n  .shipnotes.local.yml line 1: git.remote: already set"));
}

#[test]
fn a_config_that_is_not_a_map_is_a_problem() {
    for main in ["- s3cret", "s3cret"] {
        assert_eq!(
            problems_in_main(main),
            (Gate::Main, vec!["line 1: must be a map".to_owned()])
        );
    }
}

#[test]
fn a_config_of_version_1_works_without_its_template() {
    // From a template of version 1, with the forms of YAML that it used.
    let main = "\
env_files:
  - .env.none
routing:
  - subject: /^merge (branch|pull request)/i
    actions: [skip, break]
  - or:
      - subject: '/^[a-z]+(\\([^)]*\\))?!:/i'
      - body: /^BREAKING[ -]CHANGE:/m
    actions:
      - add_group: Breaking Changes
preprocessors: []
jira:
  enabled: off
  commit_body_regex: null
  filter:
    jql: \"\"
";
    let config = load_main(main).unwrap();
    assert_eq!(config.routing.len(), 2);

    let template = "markdown:\n  template: |\n    {{- /*\n      Notes.\n    */ -}}\n    ## Changelog\n";
    let (_, problems) = problems_in_main(&format!("{main}{template}"));
    assert_eq!(problems.len(), 1);
    assert!(
        problems[0].starts_with("line 18: markdown.template: template line 1: "),
        "{problems:?}"
    );
    assert!(
        problems[0].contains("write the template again in its syntax"),
        "{problems:?}"
    );
    assert!(
        problems[0].ends_with("or remove it to use the built-in template"),
        "{problems:?}"
    );
}

#[test]
fn a_token_in_the_committed_file_gives_a_warning() {
    let cases = [
        ("jira: {token: abc}", "", true),
        ("jira: {token: 'abc'}", "", true),
        ("jira: {token: ''}", "", false),
        ("jira: {token: }", "", false),
        ("jira:\n  token: ${JIRA_API_TOKEN}", "", false),
        ("groups: []", "", false),
        ("", "jira: {token: abc}", false),
    ];
    for (main, local, expected) in cases {
        let dir = folder(&[(".shipnotes.yml", main), (".shipnotes.local.yml", local)]);

        let warning = Layers::read(dir.path()).ok().unwrap().committed_token_warning;

        assert_eq!(warning.is_some(), expected, "{main} {local}");
        if let Some(warning) = warning {
            assert!(warning.contains(".shipnotes.yml: jira.token is a plain value in a committed file"));
            assert!(warning.contains("as ${NAME},"));
            assert!(!warning.contains("abc"));
        }
    }
}

#[test]
fn the_token_can_come_from_the_local_file() {
    let main = JIRA.replace("token", "#token");
    let files = [
        (".shipnotes.yml", main.as_str()),
        (".shipnotes.local.yml", "jira: {token: mine}"),
    ];

    let config = load(&files, &[], &[]).unwrap();

    assert_eq!(config.jira.token.unwrap().expose(), "mine");
}

#[test]
fn a_flag_wins_over_a_variable_and_a_variable_over_a_file() {
    let files = [(".shipnotes.yml", "jira: {filter: {jql: A}}")];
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
        ("env_files: [.env.ci, .env]", &[], Some(".env.ci")),
        ("env_files: []", &[], None),
        ("", &[r#"--env_files=[".env.ci"]"#], Some(".env.ci")),
        ("", &[r#"--env_files^=[".env.ci"]"#], Some(".env.ci")),
        ("", &[r#"--env_files+=[".env.ci"]"#], Some(".env")),
    ];
    for (main, flags, expected) in cases {
        let files = [
            (".shipnotes.yml", main),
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
        + "  filter: {jql: project = $NOT_A_REFERENCE and x}";
    let files = [(".shipnotes.yml", main.as_str()), (".env", "JIRA_API_TOKEN=from-file")];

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
    let files = [(".shipnotes.yml", "groups:\n  - name: ${TEAM}\n  - name: '$TEAM'")];

    let config = load(&files, &[("TEAM", "Frontend")], &[]).unwrap();

    assert_eq!(config.groups[0].name, "Frontend");
    assert_eq!(config.groups[1].name, "Frontend");
}

#[test]
fn a_reference_to_a_variable_that_is_not_set_is_a_problem() {
    let (gate, problems) = problems_in_main("jira:\n  token: ${NOT_SET}\ngit: {remote: a}");

    assert_eq!(gate, Gate::Overrides);
    assert_eq!(
        problems,
        ["line 2: jira.token: refers to $NOT_SET, which is not set in the environment or in an env file"]
    );
}

#[test]
fn a_reference_to_an_empty_variable_is_not_set_with_and_without_quotes() {
    for reference in ["${EMPTY}", "'${EMPTY}'"] {
        let main = format!(
            "groups:\n  - name: {reference}\njira:\n  enabled: true\n  base_url: https://a.b\n  email: a@b.co\n  \
             commit_subject_regex: /A/\n  token: {reference}\n"
        );
        let error = load(&[(".shipnotes.yml", &main)], &[("EMPTY", "")], &[]).unwrap_err();

        for problem in [
            "groups[0].name: is required: a group needs a name",
            "jira.token: is required when jira.enabled is true",
        ] {
            assert!(error.contains(problem), "{reference}: {error}");
        }
    }
}

#[test]
fn a_reference_in_env_files_is_a_problem_in_every_layer() {
    let expected = "env_files[0]: must be a path. A reference does not work here, because these files are read first";

    let (gate, problems) = problems_in_main("env_files: ['${HOME}']");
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
        &[(".shipnotes.yml", "jira:\n  fields:\n    - flagged: Flagged")],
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
    assert!(sources[0].ends_with(".shipnotes.yml line 3"));
    assert_eq!(sources[1], "flag --jira.fields+=");
}

#[test]
fn each_gate_checks_the_template_and_names_its_source_and_the_line_in_it() {
    let main = "\nmarkdown:\n  template: |\n    # Notes\n    {% for commit_hash in commits_order %}\n";
    let expected = "markdown.template: template line 2: syntax error: unexpected end of input, expected end of block";
    let cases = [
        (
            load(&[(".shipnotes.yml", main)], &[], &[]),
            "(.shipnotes.yml over the built-in default):\n  .shipnotes.yml line 3",
        ),
        (
            load(&[(".shipnotes.local.yml", main)], &[], &[]),
            "(with .shipnotes.local.yml):\n  .shipnotes.local.yml line 3",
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
    let error = load_main("markdown: {template: '{{ .commits }}'}").unwrap_err();

    assert!(
        error.contains("line 1: markdown.template: template line 1: "),
        "{error}"
    );
    assert!(error.contains("shipnotes 2 uses minijinja"), "{error}");
}
