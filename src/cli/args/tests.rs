use super::*;

/// The start of the range, the output (`None` for stdout), the format and the folder.
type Parsed = (Option<String>, Option<PathBuf>, Format, Option<PathBuf>);

/// Reads the command line of a normal run.
fn parse_run(arguments: &[&str]) -> Parsed {
    let parsed = parse_all(arguments).unwrap();
    assert!(parsed.command.is_none(), "{arguments:?} is a command");
    let run = parsed.run;
    (
        run.reference().map(str::to_owned),
        run.output(),
        run.format,
        run.repo_dir(),
    )
}

/// Reads a command line.
fn parse_all(arguments: &[&str]) -> Result<Arguments, clap::Error> {
    parse(arguments.iter().map(OsString::from))
}

#[test]
fn the_definition_is_valid() {
    Arguments::command().debug_assert();
}

#[test]
fn options_stand_before_or_after_the_ref() {
    for arguments in [["-o", "x.md", "v1.0.0"], ["v1.0.0", "--output", "x.md"]] {
        let expected = (Some("v1.0.0".into()), Some("x.md".into()), Format::Markdown, None);
        assert_eq!(parse_run(&arguments), expected);
    }
    let expected = (Some("HEAD".into()), Some("x".into()), Format::Json, Some("/r".into()));
    let arguments = ["HEAD", "--repo-dir", "/r", "--format", "json", "-o", "x"];
    assert_eq!(parse_run(&arguments), expected);
}

#[test]
fn the_format_names_the_default_output_and_a_dash_is_stdout() {
    for (arguments, output) in [
        (&[][..], Some("SHIPNOTES.md")),
        (&["--format=json"], Some("SHIPNOTES.json")),
        (&["-o", "-"], None),
        (&["--format=json", "--output", "-"], None),
        // The last value wins, so a script can add to a fixed command.
        (&["-o", "x", "-o", "y"], Some("y")),
    ] {
        assert_eq!(parse_run(arguments).1, output.map(PathBuf::from), "{arguments:?}");
    }
}

#[test]
fn an_empty_value_counts_as_not_set() {
    assert_eq!(parse_run(&["", "-o", "", "--repo-dir", ""]), parse_run(&[]));
}

#[test]
fn config_overrides_stand_anywhere_and_keep_their_order() {
    let flags = [
        "--jira.filter.jql=a = b",
        "--routing^=[]",
        "--groups+=[]",
        "--no.such.key=1",
    ];
    let parsed = parse_all(&[flags[0], "HEAD", flags[1], flags[2], flags[3]]).unwrap();

    let expected: Vec<Override> = flags.iter().filter_map(|flag| Override::from_flag(flag)).collect();
    assert_eq!(expected.len(), 4);
    assert_eq!(parsed.overrides, expected);
    assert_eq!(parsed.run.reference(), Some("HEAD"));
}

#[test]
fn a_config_flag_without_an_equals_sign_is_explained() {
    for flag in ["--jira.filter.jql", "--fail_on", "--routing^"] {
        let error = parse_all(&[flag, "[]"]).unwrap_err().to_string();
        let expected = format!("the config flag '{flag}' needs its value after '=', as in '{flag}=<value>'");
        assert!(error.contains(&expected), "{error}");
    }
}

#[test]
fn a_command_name_is_a_ref_only_after_the_terminator() {
    let command = |arguments: &[&str]| parse_all(arguments).unwrap().command;
    assert!(matches!(command(&["init", "example"]), Some(Command::Init(_))));
    assert!(matches!(command(&["render", "x"]), Some(Command::Render(_))));

    for name in ["init", "render"] {
        assert_eq!(parse_run(&["-o", "x", "--", name]).0.as_deref(), Some(name));
    }
}

#[test]
fn render_takes_the_notes_a_template_an_output_and_a_folder() {
    for (arguments, expected) in [
        (&["render", "n.json"][..], ("n.json", None, Some("SHIPNOTES.md"), None)),
        (&["render", "-", "-o", "-"], ("-", None, None, None)),
        (
            &[
                "render",
                "--template",
                "t",
                "n",
                "-o",
                "x",
                "-o",
                "y",
                "--repo-dir",
                "/r",
            ],
            ("n", Some("t"), Some("y"), Some("/r")),
        ),
        (
            &["render", "n", "--template=-", "-o=", "--repo-dir="],
            ("n", Some("-"), Some("SHIPNOTES.md"), None),
        ),
        (
            &["render", "n", "--template", ""],
            ("n", None, Some("SHIPNOTES.md"), None),
        ),
    ] {
        let Some(Command::Render(options)) = parse_all(arguments).unwrap().command else {
            panic!("{arguments:?} is not the command render");
        };
        let (notes, template, output, repo_dir) = expected;
        assert_eq!(options.notes, PathBuf::from(notes), "{arguments:?}");
        assert_eq!(options.template(), template.map(PathBuf::from), "{arguments:?}");
        assert_eq!(options.output(), output.map(PathBuf::from), "{arguments:?}");
        assert_eq!(options.repo_dir(), repo_dir.map(PathBuf::from), "{arguments:?}");
    }
}

#[test]
fn help_is_a_ref_and_not_a_command() {
    assert_eq!(parse_run(&["help"]).0.as_deref(), Some("help"));
}

#[test]
fn nothing_after_the_terminator_is_a_flag() {
    assert_eq!(parse_run(&["--", "--fail_on=[]"]).0.as_deref(), Some("--fail_on=[]"));
}

#[test]
fn wrong_arguments_are_refused() {
    for (arguments, expected) in [
        (&["--format=xml"][..], "invalid value 'xml'"),
        (&["--jql=x"], "unexpected argument '--jql'"),
        (&["a", "b"], "unexpected argument 'b'"),
        (&["a", "render"], "unexpected argument 'render'"),
        (&["-o"], "a value is required"),
        (&["--template", "x"], "unexpected argument '--template'"),
        (&["render"], "required arguments were not provided"),
        (&["render", "a.json", "b.json"], "unexpected argument 'b.json'"),
        (
            &["render", "a.json", "--format=markdown"],
            "unexpected argument '--format'",
        ),
        (&["--format=json", "render", "a.json"], "unexpected argument 'a.json'"),
        (
            &["render", "-", "--template", "-"],
            "only one of the notes and the template",
        ),
    ] {
        let error = parse_all(arguments).unwrap_err();
        assert!(error.use_stderr());
        assert!(error.to_string().contains(expected), "{error}");
    }
}

#[test]
fn init_takes_one_template_and_a_folder() {
    for arguments in [
        ["init", "jira_simple", "--repo-dir", "/r"],
        ["init", "--repo-dir", "/r", "jira_simple"],
    ] {
        let Some(Command::Init(options)) = parse_all(&arguments).unwrap().command else {
            panic!("{arguments:?} is not init");
        };
        assert_eq!(options.template, Template::JiraSimple);
        assert_eq!(options.repo_dir(), Some("/r".into()));
    }
}

#[test]
fn init_refuses_everything_else() {
    let templates = "[possible values: conventional, jira_simple, jira_conventional, example]";
    for (arguments, expected) in [
        (&["init"][..], "<conventional|jira_simple|jira_conventional|example>"),
        (&["init", "nope"], templates),
        // The built-in defaults are not a template.
        (&["init", "default"], templates),
        (&["init", "example", "example"], "unexpected argument 'example'"),
        (&["init", "example", "-o", "x"], "unexpected argument '-o'"),
        (&["init", "example", "--format=json"], "unexpected argument '--format'"),
        (&["init", "example", "--template=x"], "unexpected argument '--template'"),
        (&["init", "example", "--git.remote=x"], "init takes no config flags"),
        (&["--fail_on=[]", "init", "example"], "init takes no config flags"),
    ] {
        let error = parse_all(arguments).unwrap_err();
        assert!(error.use_stderr());
        assert!(error.to_string().contains(expected), "{arguments:?}: {error}");
    }
}
