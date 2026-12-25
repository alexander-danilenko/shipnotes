//! The time of the run.

use std::time::{SystemTime, UNIX_EPOCH};

#[cfg(test)]
mod tests;

/// Returns the current time in UTC, in RFC 3339 and in whole seconds. A clock set before 1970 gives 1970.
pub(super) fn now() -> String {
    let since_1970 = SystemTime::now().duration_since(UNIX_EPOCH).unwrap_or_default();
    rfc3339(since_1970.as_secs())
}

/// Writes a number of seconds since 1970 as an RFC 3339 time in UTC.
fn rfc3339(unix_seconds: u64) -> String {
    let (year, month, day) = date(unix_seconds / 86_400);
    let seconds = unix_seconds % 86_400;
    let (hour, minute, second) = (seconds / 3_600, seconds / 60 % 60, seconds % 60);
    format!("{year:04}-{month:02}-{day:02}T{hour:02}:{minute:02}:{second:02}Z")
}

/// Returns the year, the month and the day that are `days` after 1970-01-01 in the Gregorian calendar.
fn date(days: u64) -> (u64, u64, u64) {
    // The calendar repeats every 400 years, which have 146,097 days. The count starts on March 1 of the year 0, so that
    // a leap day is the last day of its year.
    let days = days + 719_468;
    let (cycle, day_of_cycle) = (days / 146_097, days % 146_097);
    // Without the leap days before it, each year has 365 days.
    let leap_days = day_of_cycle / 1_460 - day_of_cycle / 36_524 + day_of_cycle / 146_096;
    let year_of_cycle = (day_of_cycle - leap_days) / 365;
    let day_of_year = day_of_cycle - (365 * year_of_cycle + year_of_cycle / 4 - year_of_cycle / 100);
    // From March on, the lengths of the months repeat every five months, which have 153 days together.
    let months_since_march = (5 * day_of_year + 2) / 153;
    let day = day_of_year - (153 * months_since_march + 2) / 5 + 1;

    let year = 400 * cycle + year_of_cycle;
    if months_since_march < 10 {
        (year, months_since_march + 3, day)
    } else {
        (year + 1, months_since_march - 9, day)
    }
}
