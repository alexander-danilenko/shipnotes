package jsonoutput

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"

	"github.com/alexander-danilenko/shipnotes/internal/domain/notes"
)

// stdinPath is the input path that means "read standard input".
const stdinPath = "-"

// schemaVersionPattern finds the version a "$schema" URL is pinned to, such as
// ".../shipnotes/v1.2.0/schema/...", and captures its major number. A URL
// pinned to master (a dev build) has no version and does not match.
var schemaVersionPattern = regexp.MustCompile(`/v(\d+)\.\d+\.\d+/`)

// Reader reads back a document that the JSON Renderer wrote. It satisfies
// application.NotesReader.
type Reader struct {
	stdin io.Reader
	major string
}

// NewReader returns a Reader that reads standard input from stdin for the path
// "-", and accepts only documents whose "$schema" is pinned to major (such as
// "1"). An empty major, as in a dev build, accepts every version.
func NewReader(stdin io.Reader, major string) *Reader {
	return &Reader{stdin: stdin, major: major}
}

// Read decodes the document at path, or standard input for "-", into the
// model. Decoding is strict: a key the model does not have is an error rather
// than silently dropped, so a template sees exactly the contract. "$schema" is
// optional; when present, its pinned major version must match this binary's.
// Every error names the input.
func (r *Reader) Read(path string) (notes.ReleaseNotes, error) {
	name, raw, err := r.readAll(path)
	if err != nil {
		return notes.ReleaseNotes{}, err
	}

	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()

	var doc document
	if err := decoder.Decode(&doc); err != nil {
		return notes.ReleaseNotes{}, fmt.Errorf("%s is not a shipnotes JSON document: %w", name, err)
	}

	// The document must be the only value in the input.
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return notes.ReleaseNotes{}, fmt.Errorf("%s has more data after the JSON document", name)
	}

	if err := r.checkVersion(name, doc.Schema); err != nil {
		return notes.ReleaseNotes{}, err
	}

	return doc.ReleaseNotes, nil
}

// readAll returns the input's display name and its bytes.
func (r *Reader) readAll(path string) (string, []byte, error) {
	if path == stdinPath {
		raw, err := io.ReadAll(r.stdin)
		if err != nil {
			return "", nil, fmt.Errorf("read stdin: %w", err)
		}

		return "stdin", raw, nil
	}

	raw, err := os.ReadFile(path) //nolint:gosec // G304: reading the file the user named is the point.
	if err != nil {
		return "", nil, err
	}

	return path, raw, nil
}

// checkVersion fails when the "$schema" URL is pinned to another major version
// than this binary's: its keys may have been renamed or removed.
func (r *Reader) checkVersion(name, schemaURL string) error {
	match := schemaVersionPattern.FindStringSubmatch(schemaURL)
	if r.major == "" || match == nil || match[1] == r.major {
		return nil
	}

	return fmt.Errorf("%s was written by shipnotes v%s (its $schema is %s); "+
		"this shipnotes is v%s and reads only v%s documents", name, match[1], schemaURL, r.major, r.major)
}
