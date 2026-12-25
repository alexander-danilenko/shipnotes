use super::*;

fn parse(text: &str) -> Timestamp {
    Timestamp::parse(text).unwrap()
}

#[test]
fn a_time_is_written_in_rfc_3339_with_its_own_offset() {
    let cases = [
        ("2026-01-15T10:30:00.000+0200", "2026-01-15T10:30:00+02:00"),
        ("2026-01-15T10:30:00.000-0930", "2026-01-15T10:30:00-09:30"),
        ("2026-01-15T10:30:00.000+0000", "2026-01-15T10:30:00Z"),
        ("2026-01-15T10:30:00-0000", "2026-01-15T10:30:00Z"),
        ("2026-01-15T10:30:00Z", "2026-01-15T10:30:00Z"),
        ("2026-01-15T10:30:00+02:00", "2026-01-15T10:30:00+02:00"),
    ];
    for (text, expected) in cases {
        assert_eq!(parse(text).as_str(), expected, "{text}");
    }
}

#[test]
fn text_of_another_shape_is_no_time() {
    let cases = [
        "",
        "yesterday",
        "2026-01-15",
        "2026-01-15T10:30:00",
        "2026-01-15 10:30:00Z",
        "2026-01-15T10:30:00.000+02",
        "2026-01-15T10:30:00 UTC",
        "2026-01-15T10:30:0\u{e9}Z",
    ];
    for text in cases {
        assert_eq!(Timestamp::parse(text), None, "{text}");
    }
}

#[test]
fn the_seconds_are_those_of_unix_time() {
    let cases = [
        ("1970-01-01T00:00:00Z", 0),
        ("1970-01-01T01:02:03Z", 3_723),
        ("2026-01-15T10:30:00Z", 1_768_473_000),
        ("2026-01-15T12:30:00+0200", 1_768_473_000),
        ("2026-01-15T01:00:00-0930", 1_768_473_000),
    ];
    for (text, expected) in cases {
        assert_eq!(parse(text).unix_seconds(), expected, "{text}");
    }
}

#[test]
fn every_day_from_1899_to_2101_follows_the_day_before_it() {
    let mut expected = parse("1899-01-01T00:00:00Z").unix_seconds();
    for year in 1899..=2101 {
        let is_leap = year % 4 == 0 && (year % 100 != 0 || year % 400 == 0);
        let february = if is_leap { 29 } else { 28 };
        for (month, days) in (1..).zip([31, february, 31, 30, 31, 30, 31, 31, 30, 31, 30, 31]) {
            for day in 1..=days {
                let text = format!("{year}-{month:02}-{day:02}T00:00:00Z");
                assert_eq!(parse(&text).unix_seconds(), expected, "{text}");
                expected += 86_400;
            }
        }
    }
}
