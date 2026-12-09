package terminal

import (
	"bytes"
	"testing"
)

func TestStatusIsReplacedByTheNextMessage(t *testing.T) {
	var out bytes.Buffer

	console := &Console{out: &out, colored: true}
	console.Status("Validating commit...")
	console.Success("✓ Commit is valid")

	want := clearLine + codeCyan + "⏳ Validating commit..." + codeReset +
		clearLine + codeGreen + "✓ Commit is valid" + codeReset + "\n"
	if out.String() != want {
		t.Errorf("output = %q, want %q", out.String(), want)
	}
}

func TestStatusIsLeftOutOfRedirectedOutput(t *testing.T) {
	var out bytes.Buffer

	console := New(&out)
	console.Status("Validating commit...")
	console.Success("✓ Commit is valid")

	if want := "✓ Commit is valid\n"; out.String() != want {
		t.Errorf("output = %q, want %q", out.String(), want)
	}
}
