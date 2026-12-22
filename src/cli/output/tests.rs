use super::*;

#[test]
fn only_a_closed_pipe_is_no_error() {
    let result = |kind: io::ErrorKind| accept_closed_pipe(Err(kind.into()));
    assert!(result(io::ErrorKind::BrokenPipe).is_ok());
    assert!(result(io::ErrorKind::StorageFull).is_err());
}
