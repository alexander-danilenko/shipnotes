package stdoutput_test

import (
	"bytes"
	"errors"
	"testing"

	"github.com/alexander-danilenko/shipnotes/internal/infrastructure/stdoutput"
)

func TestWriteCopiesContentUnchangedAndReportsStdout(t *testing.T) {
	for _, content := range []string{"# Notes\n", "no trailing newline"} {
		var out bytes.Buffer

		location, err := stdoutput.New(&out).Write(content, "/repo/-")
		if err != nil {
			t.Fatalf("write %q: %v", content, err)
		}

		if out.String() != content {
			t.Errorf("written: got %q, want %q", out.String(), content)
		}

		if location != "stdout" {
			t.Errorf("location: got %q, want %q", location, "stdout")
		}
	}
}

// errClosed is what failingWriter returns.
var errClosed = errors.New("pipe closed")

// failingWriter rejects every write, like a closed pipe.
type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, errClosed }

func TestWriteReturnsTheWriterError(t *testing.T) {
	_, err := stdoutput.New(failingWriter{}).Write("notes", "-")
	if !errors.Is(err, errClosed) {
		t.Fatalf("error: got %v, want %v", err, errClosed)
	}
}
