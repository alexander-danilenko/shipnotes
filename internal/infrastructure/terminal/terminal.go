// Package terminal prints friendly, colorized status messages to the screen. It
// is the adapter that implements the domain's report.Reporter port, plus a
// couple of extra, CLI-only flourishes (the header and plain lines) used by the
// interface layer.
//
// It pulls in no external dependency: colors are plain ANSI escape codes (the
// same ones every terminal understands), and we simply skip them when the
// output is not an interactive terminal (for example when piped to a file).
package terminal

import (
	"fmt"
	"io"
	"os"
	"strings"
)

// ANSI escape codes for the handful of colors we use. Wrapping text in one of
// these and the reset code is all "coloring" actually means.
const (
	codeReset  = "\033[0m"
	codeCyan   = "\033[36m"
	codeGreen  = "\033[32m"
	codeRed    = "\033[31m"
	codeYellow = "\033[33m"
	codeDim    = "\033[2m"
	// clearLine moves the cursor to the start of the line and erases it, so
	// the next text replaces an in-progress status line.
	clearLine = "\r\033[K"
)

// Console writes status messages. Create one with New and pass it to the
// services that need to talk to the user (dependency injection). It satisfies
// the report.Reporter port.
type Console struct {
	out     io.Writer
	colored bool
	// statusShown is true while an in-progress status line is on screen,
	// waiting to be replaced by the next message.
	statusShown bool
}

// New builds a Console that writes to out. Colors are enabled only when out is
// a real terminal, so redirected or piped output stays clean and parseable.
func New(out io.Writer) *Console {
	return &Console{out: out, colored: isTerminal(out)}
}

// separatorWidth is the number of dashes in the header's divider line.
const separatorWidth = 32

// Header prints the title shown when the program starts.
func (c *Console) Header() {
	c.line(codeCyan, "🚀 Release Notes Generator")
	c.line(codeDim, strings.Repeat("━", separatorWidth))
}

// Status shows a "work in progress" line (for example "Validating commit...")
// on an interactive terminal, without a newline, so the next message replaces
// it: once an action is done, only its result stays in the log. Redirected or
// piped output gets no status lines at all, for the same reason.
func (c *Console) Status(message string) {
	if !c.colored {
		return
	}

	fmt.Fprintf(c.out, "%s%s⏳ %s%s", clearLine, codeCyan, message, codeReset)
	c.statusShown = true
}

// Success prints a green line, used for "✓ ..." confirmations.
func (c *Console) Success(message string) {
	c.line(codeGreen, message)
}

// Failure prints a red line, used for "✗ ..." results.
func (c *Console) Failure(message string) {
	c.line(codeRed, message)
}

// Warn prints a yellow warning line.
func (c *Console) Warn(message string) {
	c.line(codeYellow, message)
}

// Dim prints a muted line, used for secondary details.
func (c *Console) Dim(message string) {
	c.line(codeDim, message)
}

// Plain prints a line with no color at all.
func (c *Console) Plain(message string) {
	c.clearStatus()
	fmt.Fprintln(c.out, message)
}

// clearStatus erases an in-progress status line still on screen.
func (c *Console) clearStatus() {
	if c.statusShown {
		fmt.Fprint(c.out, clearLine)
		c.statusShown = false
	}
}

// line writes message wrapped in the given color code (or plain when colors are
// disabled) followed by a newline, replacing any in-progress status line.
func (c *Console) line(color, message string) {
	c.clearStatus()

	if c.colored {
		fmt.Fprintf(c.out, "%s%s%s\n", color, message, codeReset)

		return
	}

	fmt.Fprintln(c.out, message)
}

// isTerminal reports whether w is an interactive terminal. We only know how to
// answer this for real *os.File handles (stdout/stderr); anything else (a test
// buffer, a pipe) is treated as "not a terminal" so we omit color codes.
func isTerminal(w io.Writer) bool {
	file, ok := w.(*os.File)
	if !ok {
		return false
	}

	info, err := file.Stat()
	if err != nil {
		return false
	}

	return info.Mode()&os.ModeCharDevice != 0
}
