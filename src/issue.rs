//! A Jira ticket as Jira returned it, without the format of the Jira API.

use std::collections::BTreeMap;

/// One loaded ticket. A text is empty when Jira did not send it.
#[derive(Debug, Clone, Default, PartialEq, Eq)]
pub struct Issue {
    /// The ticket key, such as `PROJ-123`.
    pub key: String,
    /// The summary.
    pub title: String,
    /// The label of the workflow status, such as `In review`.
    pub status: String,
    /// The key of the project, such as `PROJ`.
    pub project: String,
    /// The display name of the project.
    pub project_name: String,
    /// When the ticket was created.
    pub created: Option<Timestamp>,
    /// The configured Jira fields as readable text, keyed by alias.
    pub fields: BTreeMap<String, String>,
}

/// A moment, with the UTC offset that Jira wrote it with.
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct Timestamp {
    /// The time in RFC 3339, in whole seconds.
    text: String,
    /// The seconds since 1970 in UTC, to compare times with different offsets.
    unix_seconds: i64,
}

impl Timestamp {
    /// Reads an RFC 3339 time, or the form of Jira, which has no colon in the offset: `2026-01-15T10:30:00.000+0200`.
    ///
    /// It returns `None` for text of another shape. It does not check that the day exists.
    #[must_use]
    pub fn parse(text: &str) -> Option<Self> {
        let (moment, rest) = text.split_at_checked(19)?;
        let zone = rest
            .trim_start_matches(|character: char| character == '.' || character.is_ascii_digit())
            .replace(':', "");
        if shape(moment) != "0000-00-00T00:00:00" || !matches!(shape(&zone).as_str(), "Z" | "+0000" | "-0000") {
            return None;
        }
        let local = days_since_1970(number(moment, 0, 4)?, number(moment, 5, 2)?, number(moment, 8, 2)?) * 86_400
            + number(moment, 11, 2)? * 3_600
            + number(moment, 14, 2)? * 60
            + number(moment, 17, 2)?;
        if matches!(zone.as_str(), "Z" | "+0000" | "-0000") {
            return Some(Self {
                text: format!("{moment}Z"),
                unix_seconds: local,
            });
        }
        let (hours, minutes) = zone.split_at_checked(3)?;
        let offset = number(&zone, 1, 2)? * 3_600 + number(&zone, 3, 2)? * 60;
        Some(Self {
            text: format!("{moment}{hours}:{minutes}"),
            unix_seconds: if zone.starts_with('-') {
                local + offset
            } else {
                local - offset
            },
        })
    }

    /// Returns the time in RFC 3339, with its own offset and without fractions of a second.
    #[must_use]
    pub fn as_str(&self) -> &str {
        &self.text
    }

    /// Returns the seconds since 1970 in UTC.
    #[must_use]
    pub fn unix_seconds(&self) -> i64 {
        self.unix_seconds
    }
}

/// Replaces every digit with `0`, to compare the shape of a text.
fn shape(text: &str) -> String {
    text.replace(|character: char| character.is_ascii_digit(), "0")
}

/// Reads the number of `length` digits at `start`.
fn number(text: &str, start: usize, length: usize) -> Option<i64> {
    text.get(start..start + length)?.parse().ok()
}

/// Counts the days from 1970-01-01 to a date of the Gregorian calendar.
fn days_since_1970(year: i64, month: i64, day: i64) -> i64 {
    // The year starts in March here, so that the leap day is its last day.
    let (year, months_since_march) = if month > 2 {
        (year, month - 3)
    } else {
        (year - 1, month + 9)
    };
    // From March on, the lengths of the months repeat every five months, which have 153 days together.
    let day_of_year = (153 * months_since_march + 2) / 5 + day;
    365 * year + year / 4 - year / 100 + year / 400 + day_of_year - 719_469
}

#[cfg(test)]
mod tests;
