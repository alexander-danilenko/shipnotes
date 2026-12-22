use super::*;

fn numbers(topic: &str) -> Vec<u64> {
    pull_requests(None, topic)
        .into_iter()
        .map(|found| found.number)
        .collect()
}

#[test]
fn a_topic_names_pull_requests_in_parentheses() {
    let cases: [(&str, &[u64]); 7] = [
        ("feat: x", &[]),
        ("feat: x (#7) and (#12)", &[7, 12]),
        ("feat: x (#7), again (#7)", &[7]),
        ("feat: x #7, (7), (#), (#a), (#7a), (#+7), (#7", &[]),
        ("(#1 (#2) (#(#3)", &[2, 3]),
        ("too large to be real (#99999999999999999999)", &[]),
        ("(#5)", &[5]),
    ];
    for (topic, expected) in cases {
        assert_eq!(numbers(topic), expected, "{topic}");
    }
}
