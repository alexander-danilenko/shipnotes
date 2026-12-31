// Package stdoutput writes the rendered release notes to standard output
// unchanged, so they can be piped into another program (`shipnotes -o - |
// pbcopy`). It is the adapter behind the application's Writer port that the cli
// picks for `-o -`; fileoutput is the one it picks for a file.
package stdoutput

import "io"

// location is what Write reports in place of a file path.
const location = "stdout"

// Writer writes the notes to an io.Writer, normally os.Stdout.
type Writer struct {
	out io.Writer
}

// New returns a Writer that writes to out.
func New(out io.Writer) *Writer {
	return &Writer{out: out}
}

// Write copies content to the output unchanged, so `-o - > X.md` produces the
// same bytes as `-o X.md`, and returns "stdout" as the location written. The
// path is ignored: the application always resolves one, but there is no file.
func (w *Writer) Write(content, _ string) (string, error) {
	if _, err := io.WriteString(w.out, content); err != nil {
		return "", err
	}

	return location, nil
}
