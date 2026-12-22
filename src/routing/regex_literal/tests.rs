use proptest::prelude::*;

use super::*;

/// Tells whether the regex `literal` matches `text`.
fn matches(literal: &str, text: &str) -> bool {
    parse_regex(literal).unwrap().is_match(text)
}

/// Returns the message for a `literal` that is not accepted.
fn message(literal: &str) -> String {
    parse_regex(literal).unwrap_err().to_string()
}

#[test]
fn flags_change_how_the_pattern_matches() {
    for (literal, text, expected) in [
        ("/^fix/", "Fix: bug", false),
        ("/^fix/i", "FIX: bug", true),
        ("/a.b/", "a\nb", false),
        ("/a.b/s", "a\nb", true),
        ("/^b$/", "a\nb", false),
        ("/^b$/m", "a\nb", true),
        ("/^B$/im", "a\nb", true),
        ("/^B.c$/smi", "a\nb\nc", true),
        ("/^fix/ii", "FIX: bug", true),
    ] {
        assert_eq!(matches(literal, text), expected, "{literal} on {text:?}");
    }
}

#[test]
fn a_slash_in_the_pattern_needs_no_escape() {
    assert!(matches("/^a/b/", "a/b"));
    assert!(matches(r"/^a\/b/", "a/b"));
    assert!(matches("///", "a/b"));
}

#[test]
fn a_literal_without_two_slashes_shows_the_notation() {
    for literal in ["", "/", "^fix", "/^fix", "^fix/i", " /^fix/"] {
        assert_eq!(
            message(literal),
            format!("regex {literal:?} must be written as /pattern/flags, for example /^fix/i")
        );
    }
}

#[test]
fn an_empty_pattern_is_rejected() {
    assert_eq!(
        message("//i"),
        r#"regex "//i" has an empty pattern, which matches everything"#
    );
}

#[test]
fn an_unknown_flag_is_named() {
    assert_eq!(
        message("/a/ixg"),
        r#"regex "/a/ixg" has unknown flag 'x'; allowed flags are i, m and s"#
    );
}

#[test]
fn an_invalid_pattern_shows_the_reason() {
    let message = message("/(fix/");
    assert!(message.starts_with(r#"regex "/(fix/" is invalid: "#), "{message}");
    assert!(message.contains("unclosed group"), "{message}");
}

#[test]
fn lookaround_is_rejected_with_the_way_to_write_it() {
    for literal in ["/a(?=b)/", "/a(?!b)/", "/(?<=a)b/", "/(?<!a)b/"] {
        assert_eq!(
            message(literal),
            format!(
                "regex {literal:?} uses lookahead or lookbehind, which is not supported; \
                in a routing rule, put the pattern to exclude under `not`"
            )
        );
    }
}

#[test]
fn another_error_in_a_pattern_that_only_looks_like_lookaround_shows_its_own_reason() {
    for (literal, reason) in [
        (r"/\(?=(/", "unclosed group"),
        ("/[(?=]+(fix/", "unclosed group"),
        (r"/\Q(?=\E/", "unrecognized escape sequence"),
    ] {
        let message = message(literal);
        assert!(message.contains("is invalid"), "{message}");
        assert!(message.contains(reason), "{message}");
    }
}

#[test]
fn a_valid_pattern_that_only_looks_like_lookaround_is_accepted() {
    assert!(matches("/[(?=]/", "="));
}

/// The known difference from v1, where these classes match ASCII only: there, every answer is the opposite.
#[test]
fn word_digit_space_and_boundary_classes_know_unicode() {
    for (literal, text, in_v2) in [
        (r"/^\w+$/", "größe", true),
        (r"/^\d+$/", "٤٢", true),
        (r"/^a\sb$/", "a\u{a0}b", true),
        (r"/\bfix/", "éfix", false),
    ] {
        assert_eq!(matches(literal, text), in_v2, "{literal} on {text:?}");
    }
    // An ASCII class still matches ASCII only.
    assert!(!matches("/^[0-9]+$/", "٤٢"));
    assert!(!matches(r"/^(?-u:\w)+$/", "größe"));
}

/// v1 also accepts these patterns, but there every answer is the opposite.
#[test]
fn syntax_that_means_something_else_than_in_v1() {
    for (literal, text, in_v2) in [
        // In Go, a set operator in a class is plain characters.
        ("/^[a-z&&[^b]]$/", "c", true),
        ("/^[a-z--b]$/", "b", false),
        ("/^[a-z~~b]$/", "b", false),
        // In Go, a bracket in a class is a plain character. Here it starts a nested class.
        ("/^[[A-Z]+]/", "[ABC] x", false),
        ("/^[[a]]$/", "a", true),
        // In Go, the braces after a word boundary are plain characters.
        (r"/\b{start}/", "a", true),
        (r"/\b{end}/", "a", true),
        (r"/\b{start-half}/", "a", true),
        (r"/\b{end-half}/", "a", true),
        // In Go, an escaped angle bracket is the character itself.
        (r"/\<tag\>/", "tag", true),
    ] {
        assert_eq!(matches(literal, text), in_v2, "{literal} on {text:?}");
    }
}

#[test]
fn syntax_that_only_v1_accepts_is_an_error() {
    for literal in [
        r"/\Qa.b\E/",
        r"/\101/",
        "/a{/",
        "/a{,2}/",
        "/{a}/",
        "/[[]/",
        r"/\p{^Greek}/",
    ] {
        assert!(message(literal).contains("is invalid"), "{literal}");
    }
}

#[test]
fn syntax_that_only_v2_accepts() {
    assert!(matches("/^a{1001}$/", &"a".repeat(1001)));
    assert!(matches("/^a**$/", "aa"));
    assert!(matches("/(?x) a b # comment/", "ab"));
}

#[test]
fn syntax_that_both_versions_read_the_same() {
    for (literal, text, expected) in [
        (r"/a\z/", "a", true),
        (r"/a\z/", "a\n", false),
        ("/a$/", "a\n", false),
        (r"/^\pN$/", "٤", true),
        (r"/^\p{Greek}$/", "λ", true),
        ("/^[[:alpha:]]$/", "é", false),
        ("/^(?P<key>a)(?<other>b)$/", "ab", true),
        ("/^(?i)fix$/", "FIX", true),
    ] {
        assert_eq!(matches(literal, text), expected, "{literal} on {text:?}");
    }
    for literal in [r"/\C/", r"/a\Z/", r"/(a)\1/", "/(?>a)/"] {
        assert!(parse_regex(literal).is_err(), "{literal}");
    }
}

#[test]
fn a_pattern_that_needs_too_much_memory_is_an_error() {
    assert!(message(r"/((\w{100}){100}){100}/").contains("size limit"));
}

proptest! {
    #[test]
    fn any_text_gives_a_regex_or_an_error_that_quotes_it(literal in any::<String>()) {
        if let Err(error) = parse_regex(&literal) {
            let start = format!("regex {literal:?} ");
            prop_assert!(error.to_string().starts_with(&start));
        }
    }

    #[test]
    fn an_escaped_text_between_slashes_matches_exactly_that_text(
        text in "(?s).*[/a-z].*", other in any::<String>(), flags in "[ms]{0,3}",
    ) {
        let literal = format!(r"/\A{}\z/{flags}", regex::escape(&text));
        let regex = parse_regex(&literal).unwrap();
        prop_assert!(regex.is_match(&text));
        prop_assert_eq!(regex.is_match(&other), other == text);
    }

    #[test]
    fn the_pattern_reaches_the_engine_unchanged(pattern in "[a-z/]{1,20}", flags in "[ims]{0,4}") {
        let regex = parse_regex(&format!("/{pattern}/{flags}")).unwrap();
        prop_assert_eq!(regex.as_str(), pattern);
    }

    #[test]
    fn a_flag_outside_i_m_and_s_is_named(before in "[ims]{0,3}", flag in "[^ims/]", after in "[^/]{0,3}") {
        let error = parse_regex(&format!("/a/{before}{flag}{after}")).unwrap_err();
        let named = matches!(error, RegexLiteralError::UnknownFlag { flag: found, .. } if flag == found.to_string());
        prop_assert!(named);
    }
}
