use super::*;
use crate::issue::Timestamp;

#[test]
fn a_time_is_rfc_3339_in_utc() {
    let cases = [
        (0, "1970-01-01T00:00:00Z"),
        (951_782_399, "2000-02-28T23:59:59Z"),
        (951_782_400, "2000-02-29T00:00:00Z"),
        (1_798_761_599, "2026-12-31T23:59:59Z"),
        (1_798_761_600, "2027-01-01T00:00:00Z"),
        (4_107_542_400, "2100-03-01T00:00:00Z"),
    ];
    for (seconds, expected) in cases {
        assert_eq!(rfc3339(seconds), expected);
    }
}

/// `Timestamp` counts the days in another way, so the two check each other.
#[test]
fn every_day_reads_back_as_the_same_moment() {
    for day in 0..160_000_u64 {
        let seconds = day * 86_400 + day % 86_400;
        let time = Timestamp::parse(&rfc3339(seconds)).unwrap();
        assert_eq!(u64::try_from(time.unix_seconds()), Ok(seconds), "{}", time.as_str());
    }
}

#[test]
fn now_is_the_current_time() {
    let seconds = || SystemTime::now().duration_since(UNIX_EPOCH).unwrap().as_secs();
    let before = seconds();
    let now = u64::try_from(Timestamp::parse(&now()).unwrap().unix_seconds()).unwrap();
    assert!((before..=seconds()).contains(&now));
}
