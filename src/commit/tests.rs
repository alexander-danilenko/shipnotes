use super::*;

const FIRST: &str = "1234567890abcdef1234567890abcdef12345678";
const SECOND: &str = "fedcba0987654321fedcba0987654321fedcba09";

fn commit(message: &str) -> Commit {
    Commit {
        hash: FIRST.into(),
        authors: Vec::new(),
        topic: String::new(),
        message: message.into(),
        shipped_evidence: Vec::new(),
    }
}

#[test]
fn a_cherry_pick_trailer_names_the_source() {
    let cases = [
        ("nothing in an empty message", String::new(), vec![]),
        ("nothing without a trailer", "feat: a\n\nJust text.".into(), vec![]),
        (
            "one source",
            format!("feat: a\n\n(cherry picked from commit {FIRST})"),
            vec![FIRST],
        ),
        (
            "every source, in the order of the message",
            format!("feat: a\n\n(cherry picked from commit {FIRST})\n(cherry picked from commit {SECOND})"),
            vec![FIRST, SECOND],
        ),
        (
            "a repeated source once",
            format!("(cherry picked from commit {FIRST})\n(cherry picked from commit {FIRST})"),
            vec![FIRST],
        ),
        (
            "an indented trailer",
            format!("feat: a\n\n    (cherry picked from commit {FIRST})"),
            vec![FIRST],
        ),
        (
            "a short hash",
            "(cherry picked from commit abcdef1)".into(),
            vec!["abcdef1"],
        ),
    ];
    for (rule, message, expected) in cases {
        assert_eq!(commit(&message).cherry_pick_sources(), expected, "{rule}");
    }
}

#[test]
fn a_revert_line_names_the_reverted_commit() {
    let cases = [
        ("nothing in an empty message", String::new(), vec![]),
        (
            "the line of git revert",
            format!("Revert \"feat: A\"\n\nThis reverts commit {FIRST}."),
            vec![FIRST],
        ),
        (
            "a repeated hash once",
            format!("This reverts commit {FIRST}.\nThis reverts commit {FIRST}."),
            vec![FIRST],
        ),
        (
            "a hash at the end of the message",
            format!("This reverts commit {FIRST}"),
            vec![FIRST],
        ),
    ];
    for (rule, message, expected) in cases {
        assert_eq!(commit(&message).reverted_commits(), expected, "{rule}");
    }
}

#[test]
fn text_that_git_does_not_write_as_a_hash_is_ignored() {
    let too_long = format!("{FIRST}9");
    for hash in ["", "abc123", "123456z", "1234567z", "1234567_", "ABCDEF1", &too_long] {
        let message = format!("(cherry picked from commit {hash})\nThis reverts commit {hash}.");
        let commit = commit(&message);
        assert_eq!(commit.cherry_pick_sources(), [""; 0], "cherry-pick of {hash:?}");
        assert_eq!(commit.reverted_commits(), [""; 0], "revert of {hash:?}");
    }
}

#[test]
fn a_commit_with_evidence_is_already_shipped() {
    let mut commit = commit("fix: a");
    assert!(!commit.is_already_shipped());
    commit.shipped_evidence.push(ShippedEvidence {
        method: EvidenceMethod::PatchId,
        hash: SECOND.into(),
    });
    assert!(commit.is_already_shipped());
}

#[test]
fn a_short_hash_has_seven_characters() {
    assert_eq!(short_hash(FIRST), "1234567");
    assert_eq!(short_hash("abc"), "abc");
}
