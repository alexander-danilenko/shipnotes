use std::io;

use super::*;

/// Writes one message of each kind.
fn write_all_kinds(is_colored: bool) -> String {
    let mut out = Vec::new();
    let mut console = Console::new(&mut out, is_colored);
    console.header();
    console.success("written");
    console.failure("broken");
    console.warn("careful");
    console.note("detail");
    String::from_utf8(out).unwrap()
}

#[test]
fn each_kind_of_message_has_its_colour() {
    let expected = "\x1b[36m🚀 Release Notes Generator\x1b[0m\n\
        \x1b[2m━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━\x1b[0m\n\
        \x1b[32mwritten\x1b[0m\n\
        \x1b[31mbroken\x1b[0m\n\
        \x1b[33m⚠️  careful\x1b[0m\n\
        \x1b[2mdetail\x1b[0m\n";
    assert_eq!(write_all_kinds(true), expected);
}

#[test]
fn without_colours_there_are_no_ansi_codes() {
    let expected =
        "🚀 Release Notes Generator\n━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━\nwritten\nbroken\n⚠️  careful\ndetail\n";
    assert_eq!(write_all_kinds(false), expected);
}

#[test]
fn colours_need_a_terminal_and_no_value_in_no_color() {
    assert!(wants_color(true, None));
    assert!(wants_color(true, Some(OsStr::new(""))));
    assert!(!wants_color(true, Some(OsStr::new("1"))));
    assert!(!wants_color(false, None));
}

/// An output that nobody reads. It counts the tries.
struct Closed(usize);

impl Write for Closed {
    fn write(&mut self, _: &[u8]) -> io::Result<usize> {
        self.0 += 1;
        Err(io::ErrorKind::BrokenPipe.into())
    }

    fn flush(&mut self) -> io::Result<()> {
        Ok(())
    }
}

#[test]
fn after_a_failed_write_the_console_stays_silent() {
    let mut out = Closed(0);
    let mut console = Console::new(&mut out, false);
    console.note("one");
    console.note("two");
    assert_eq!(out.0, 1);
}
