use super::*;

/// Holds for every commit.
fn yes() -> Condition {
    Condition::All(Vec::new())
}

/// Holds for no commit.
fn no() -> Condition {
    Condition::Any(Vec::new())
}

fn rule(id: &str, when: Condition, actions: Vec<Action>) -> Rule {
    Rule {
        id: id.to_owned(),
        name: None,
        when,
        actions,
    }
}

/// Makes one rule that always matches for each list of actions, named `routing[<index>]`.
fn matching<const N: usize>(rules: [Vec<Action>; N]) -> Vec<Rule> {
    rules
        .into_iter()
        .enumerate()
        .map(|(index, actions)| rule(&format!("routing[{index}]"), yes(), actions))
        .collect()
}

fn add_group(name: &str) -> Action {
    Action::AddGroup(name.to_owned())
}

fn tag(name: &str) -> Action {
    Action::Tag(name.to_owned())
}

fn fail(reason: &str) -> Action {
    Action::Fail(reason.to_owned())
}

fn run(rules: &[Rule]) -> Outcome<'_> {
    classify(rules, &Commit::default())
}

#[test]
fn a_rule_that_does_not_hold_does_nothing_and_leaves_no_step() {
    let rules = [rule(
        "never",
        no(),
        vec![add_group("A"), tag("a"), fail("x"), Action::Skip],
    )];
    assert_eq!(run(&rules), Outcome::default());
}

#[test]
fn a_rule_that_does_not_hold_does_not_stop_the_next_one() {
    let rules = [
        rule("never", no(), vec![Action::Break]),
        rule("always", yes(), vec![add_group("A")]),
    ];
    assert_eq!(run(&rules).groups, ["A"]);
}

#[test]
fn every_matching_rule_adds_its_groups_in_rule_order() {
    let rules = matching([vec![add_group("First")], vec![add_group("Second")]]);
    assert_eq!(run(&rules).groups, ["First", "Second"]);
}

#[test]
fn a_group_is_added_once_and_only_the_first_step_lists_it() {
    let rules = matching([
        vec![add_group("A"), add_group("B"), add_group("A")],
        vec![add_group("A")],
    ]);
    let outcome = run(&rules);
    assert_eq!(outcome.groups, ["A", "B"]);
    assert_eq!(outcome.steps[0].added_groups, ["A", "B"]);
    assert_eq!(outcome.steps[1].added_groups, [""; 0]);
}

#[test]
fn a_tag_is_added_once_and_only_the_first_step_lists_it() {
    let rules = matching([
        vec![tag("ui"), add_group("A"), tag("breaking")],
        vec![tag("ui"), tag("security")],
    ]);
    let outcome = run(&rules);
    assert_eq!(outcome.groups, ["A"]);
    assert_eq!(outcome.tags, ["ui", "breaking", "security"]);
    assert_eq!(outcome.steps[0].added_tags, ["ui", "breaking"]);
    assert_eq!(outcome.steps[1].added_tags, ["security"]);
}

#[test]
fn a_failure_is_recorded_once_and_only_the_first_step_lists_it() {
    let rules = matching([vec![fail("x")], vec![fail("y"), fail("x")]]);
    let outcome = run(&rules);
    assert_eq!(outcome.failures, ["x", "y"]);
    assert_eq!(outcome.steps[0].added_failures, ["x"]);
    assert_eq!(outcome.steps[1].added_failures, ["y"]);
}

#[test]
fn a_failure_does_not_stop_the_rules() {
    let rules = matching([vec![fail("not in filter")], vec![add_group("A")]]);
    let outcome = run(&rules);
    assert_eq!(outcome.failures, ["not in filter"]);
    assert_eq!(outcome.groups, ["A"]);
    assert!(!outcome.steps[0].stopped);
}

#[test]
fn break_stops_the_later_rules_but_not_the_rest_of_its_own_rule() {
    let rules = matching([
        vec![Action::Break, add_group("Same rule"), fail("x")],
        vec![add_group("Later rule"), fail("y")],
    ]);
    let step = Step {
        rule_id: "routing[0]",
        added_groups: vec!["Same rule"],
        added_failures: vec!["x"],
        stopped: true,
        ..Step::default()
    };
    let expected = Outcome {
        groups: vec!["Same rule"],
        failures: vec!["x"],
        steps: vec![step],
        ..Outcome::default()
    };
    assert_eq!(run(&rules), expected);
}

#[test]
fn skip_stops_at_once_and_drops_the_groups_and_tags_but_not_the_steps() {
    let rules = matching([
        vec![add_group("A"), tag("ui")],
        vec![add_group("B"), Action::Skip, add_group("C")],
        vec![add_group("D")],
    ]);
    let grouped = Step {
        rule_id: "routing[0]",
        added_groups: vec!["A"],
        added_tags: vec!["ui"],
        ..Step::default()
    };
    let skipped = Step {
        rule_id: "routing[1]",
        added_groups: vec!["B"],
        stopped: true,
        ..Step::default()
    };
    let expected = Outcome {
        skipped: true,
        steps: vec![grouped, skipped],
        ..Outcome::default()
    };
    assert_eq!(run(&rules), expected);
}

#[test]
fn skip_keeps_a_failure_recorded_before_it() {
    let rules = matching([vec![fail("x")], vec![add_group("A"), fail("y"), Action::Skip]]);
    let outcome = run(&rules);
    assert!(outcome.skipped);
    assert_eq!(outcome.groups, [""; 0]);
    assert_eq!(outcome.failures, ["x", "y"]);
}

#[test]
fn a_failure_after_skip_is_never_recorded() {
    let rules = matching([vec![Action::Skip, fail("x")]]);
    let outcome = run(&rules);
    assert!(outcome.skipped);
    assert_eq!(outcome.failures, [""; 0]);
}

#[test]
fn skip_after_break_in_the_same_rule_still_skips() {
    let rules = matching([vec![Action::Break, Action::Skip]]);
    assert!(run(&rules).skipped);
}
