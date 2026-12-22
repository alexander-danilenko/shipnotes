use super::*;
use crate::commit::Commit;
use crate::notes::builder::tests::{REPOSITORY, commit, issue, jira, rule, settings, when};
use crate::notes::{Jira, build};
use crate::routing::{Action, parse_regex};

const FULL_HASH: &str = "abc1234def5678901234567890abcdef12345678";

/// What GitHub has in these tests: some pull requests, and [`FULL_HASH`] under some names.
fn github<const P: usize, const H: usize>(
    pull_requests: [u64; P],
    hashes: [&str; H],
) -> (BTreeSet<u64>, BTreeMap<String, String>) {
    let commits = hashes.map(|hash| (hash.to_owned(), FULL_HASH.to_owned()));
    (pull_requests.into(), commits.into())
}

/// The notes of one commit `a1` with this message.
fn notes_of(message: &str) -> ReleaseNotes {
    build(&[commit("a1", message)], &settings([]), None)
}

/// The body of a commit with this message after the GitHub links are in.
fn with_github_links(message: &str, (pull_requests, commits): &(BTreeSet<u64>, BTreeMap<String, String>)) -> String {
    let mut notes = notes_of(message);
    Linker::new().unwrap().link_github(&mut notes, pull_requests, commits);
    notes.commits["a1"].body.clone()
}

/// The notes of `commits` after the ticket links are in.
fn with_ticket_links(commits: &[Commit], jira: &Jira) -> ReleaseNotes {
    let mut notes = build(commits, &settings([]), Some(jira));
    Linker::new().unwrap().link_tickets(&mut notes).unwrap();
    notes
}

#[test]
fn only_a_pull_request_that_exists_becomes_a_link() {
    let (pull_requests, commits) = github([1234], []);
    let mut notes = notes_of("fix: login timeout (#1234) (#12)");
    let before = notes.commits["a1"].pull_requests.clone();

    Linker::new().unwrap().link_github(&mut notes, &pull_requests, &commits);

    let commit = &notes.commits["a1"];
    let expected = format!("fix: login timeout [(#1234)]({REPOSITORY}/pull/1234) (#12)");
    assert_eq!(commit.topic, expected);
    assert_eq!(commit.body, expected);
    assert_eq!(commit.pull_requests, before);
}

#[test]
fn only_a_hash_that_exists_becomes_a_link_to_the_full_hash() {
    let body = with_github_links(
        "Revert \"feat: x\"\n\nThis reverts commit abc1234. Not a hash: deadbeef.",
        &github([], ["abc1234"]),
    );
    let expected = format!(
        "Revert \"feat: x\"\n\nThis reverts commit [abc1234]({REPOSITORY}/commit/{FULL_HASH}). Not a hash: deadbeef."
    );
    assert_eq!(body, expected);
}

#[test]
fn a_full_hash_keeps_its_text() {
    let body = with_github_links(
        &format!("fix: y\n\n(cherry picked from commit {FULL_HASH})"),
        &github([], [FULL_HASH]),
    );
    let expected = format!("fix: y\n\n(cherry picked from commit [{FULL_HASH}]({REPOSITORY}/commit/{FULL_HASH}))");
    assert_eq!(body, expected);
}

#[test]
fn urls_and_existing_links_stay_as_they_are() {
    let github = github([7], ["abc1234"]);
    for text in [
        "See https://github.com/acme/widgets/commit/abc1234 and [(#7)](https://x.test/7).",
        "[abc1234](docs/abc1234.md)",
        "(see:https://x.test/(#7))",
        "[two\nlines (#7)](x)",
    ] {
        assert_eq!(with_github_links(text, &github), text);
        let notes = notes_of(text);
        let candidates = Linker::new().unwrap().github_candidates(&notes).to_owned_parts();
        assert_eq!(candidates, (vec![], vec![]), "{text}");
    }
}

#[test]
fn text_between_links_gets_links_too() {
    let body = with_github_links("(#7) https://x.test (#7) [a](b) (#7)", &github([7], []));
    let link = format!("[(#7)]({REPOSITORY}/pull/7)");
    assert_eq!(body, format!("{link} https://x.test {link} [a](b) {link}"));
}

#[test]
fn a_linked_pull_request_is_not_linked_again_as_a_hash() {
    // A number with seven digits is also a valid short hash.
    let body = with_github_links("feat: z (#1234567)", &github([1_234_567], ["1234567"]));
    assert_eq!(body, format!("feat: z [(#1234567)]({REPOSITORY}/pull/1234567)"));
}

#[test]
fn the_candidates_are_each_reference_once() {
    let notes = notes_of(&format!(
        "feat: a (#2) (#1) (#2)\n\n#3 (#4 (#5a) (#{0}{0}{0})\ncafe1234, abc123 ABC1234 xabc1234 \
        abc1234_ {FULL_HASH}0 cafe1234 `beef123` {FULL_HASH}",
        "99999999999999999999"
    ));
    let candidates = Linker::new().unwrap().github_candidates(&notes).to_owned_parts();
    let hashes = [FULL_HASH, "beef123", "cafe1234"].map(str::to_owned);
    assert_eq!(candidates, (vec![1, 2], hashes.into()));
}

impl GithubCandidates<'_> {
    /// Returns both lists in a form that is short to compare.
    fn to_owned_parts(&self) -> (Vec<u64>, Vec<String>) {
        (
            self.pull_requests.iter().copied().collect(),
            self.hashes.iter().map(|&hash| hash.to_owned()).collect(),
        )
    }
}

#[test]
fn the_rules_see_the_original_text_and_a_skipped_commit_stays_raw() {
    let rules = [
        rule("skip", when("subject", "/^chore/"), [Action::Skip]),
        rule(
            "merged",
            when("subject", r"/\(#\d+\)$/"),
            [Action::AddGroup("Merged".into())],
        ),
    ];
    let commits = [commit("a1", "chore: bump abc1234 (#1)"), commit("b2", "feat: w (#1)")];
    let mut notes = build(&commits, &settings(rules), None);
    let linker = Linker::new().unwrap();

    assert_eq!(linker.github_candidates(&notes).to_owned_parts(), (vec![1], vec![]));
    let (pull_requests, hashes) = github([1], ["abc1234"]);
    linker.link_github(&mut notes, &pull_requests, &hashes);

    assert_eq!(notes.skipped_commits["a1"].body, "chore: bump abc1234 (#1)");
    assert_eq!(notes.commits["b2"].groups, ["Merged"]);
    assert_eq!(
        notes.commits["b2"].topic,
        format!("feat: w [(#1)]({REPOSITORY}/pull/1)")
    );
}

#[test]
fn only_the_ticket_keys_of_the_commit_become_links() {
    let mut jira = jira([
        issue("FE-1", "Done", 1),
        issue("FE-2", "Done", 2),
        issue("OPS-9", "Done", 3),
    ]);
    jira.patterns.body = Some(parse_regex("/refs ([a-z]+-[0-9]+)/i").unwrap());
    let commits = [
        commit(
            "a1",
            "FE-1: fix\n\nrefs fe-2, not FE-12, XFE-1 or OPS-9.\n\
            See https://acme.atlassian.net/browse/FE-1 and [FE-1](https://example.com).",
        ),
        commit("b2", "OPS-9: other"),
    ];

    let notes = with_ticket_links(&commits, &jira);

    // The text keeps the case of the key, and the URL has it in upper case.
    let commit = &notes.commits["a1"];
    assert_eq!(commit.topic, "[FE-1](https://acme.atlassian.net/browse/FE-1): fix");
    assert_eq!(
        commit.body,
        "[FE-1](https://acme.atlassian.net/browse/FE-1): fix\n\n\
        refs [fe-2](https://acme.atlassian.net/browse/FE-2), not FE-12, XFE-1 or OPS-9.\n\
        See https://acme.atlassian.net/browse/FE-1 and [FE-1](https://example.com)."
    );
}

#[test]
fn a_ticket_that_jira_does_not_know_still_gets_a_link() {
    let notes = with_ticket_links(&[commit("a1", "FE-404: x")], &jira([]));
    assert_eq!(
        notes.commits["a1"].topic,
        "[FE-404](https://acme.atlassian.net/browse/FE-404): x"
    );
}

#[test]
fn a_ticket_key_between_letters_that_are_not_ascii_becomes_a_link() {
    let mut jira = jira([]);
    jira.patterns.subject = parse_regex("/FE-[0-9]+/").unwrap();
    let notes = with_ticket_links(&[commit("a1", "修复FE-1问题")], &jira);
    assert_eq!(
        notes.commits["a1"].topic,
        "修复[FE-1](https://acme.atlassian.net/browse/FE-1)问题"
    );
}

#[test]
fn a_ticket_key_is_literal_text() {
    let mut jira = jira([]);
    jira.patterns.subject = parse_regex("/^[A-Z.]+-[0-9]+/").unwrap();
    let notes = with_ticket_links(&[commit("a1", "F.E-1: not FXE-1")], &jira);
    assert_eq!(
        notes.commits["a1"].topic,
        "[F.E-1](https://acme.atlassian.net/browse/F.E-1): not FXE-1"
    );
}

#[test]
fn a_ticket_key_inside_a_github_link_is_not_linked_again() {
    let mut jira = jira([]);
    jira.patterns.subject = parse_regex(r"/[A-Z]+-\d+|\b7\b|abc1234/").unwrap();
    let mut notes = build(&[commit("a1", "FE-1: x (#7) abc1234")], &settings([]), Some(&jira));
    let linker = Linker::new().unwrap();

    let (pull_requests, commits) = github([7], ["abc1234"]);
    linker.link_github(&mut notes, &pull_requests, &commits);
    linker.link_tickets(&mut notes).unwrap();

    let expected = format!(
        "[FE-1](https://acme.atlassian.net/browse/FE-1): x [(#7)]({REPOSITORY}/pull/7) \
        [abc1234]({REPOSITORY}/commit/{FULL_HASH})"
    );
    assert_eq!(notes.commits["a1"].topic, expected);
}
