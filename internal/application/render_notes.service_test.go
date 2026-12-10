package application_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/alexander-danilenko/shipnotes/internal/application"
	"github.com/alexander-danilenko/shipnotes/internal/domain/notes"
)

// fakeReader returns a fixed model, or a fixed error, and records the path.
type fakeReader struct {
	model   notes.ReleaseNotes
	err     error
	gotPath string
}

func (f *fakeReader) Read(path string) (notes.ReleaseNotes, error) {
	f.gotPath = path

	return f.model, f.err
}

// failingRenderer stands in for a template that looks up a missing key.
type failingRenderer struct{}

func (failingRenderer) Render(notes.ReleaseNotes) (string, error) {
	return "", errors.New(`map has no entry for key "summary"`)
}

func TestRenderServiceReadsRendersAndWrites(t *testing.T) {
	reader := &fakeReader{}
	writer := &fakeWriter{}

	location, err := application.NewRenderService(reader, fakeRenderer{out: "RENDERED"}, writer).
		Run("notes.json", "/repo/SHIPNOTES.md")
	if err != nil {
		t.Fatalf("run: %v", err)
	}

	if reader.gotPath != "notes.json" || writer.gotPath != "/repo/SHIPNOTES.md" || writer.gotContent != "RENDERED" {
		t.Errorf("read %q, wrote %q to %q", reader.gotPath, writer.gotContent, writer.gotPath)
	}

	if location != "/repo/SHIPNOTES.md" {
		t.Errorf("location = %q, want the writer's", location)
	}
}

func TestRenderServiceNamesTheInputOnRenderError(t *testing.T) {
	writer := &fakeWriter{}

	_, err := application.NewRenderService(&fakeReader{}, failingRenderer{}, writer).Run("qa.json", "out.md")
	if err == nil || !strings.Contains(err.Error(), "qa.json") || !strings.Contains(err.Error(), "summary") {
		t.Fatalf("error = %v, want it to name qa.json and the missing key", err)
	}

	if writer.gotPath != "" {
		t.Error("nothing must be written when rendering fails")
	}
}

func TestRenderServiceStopsOnReadError(t *testing.T) {
	writer := &fakeWriter{}
	reader := &fakeReader{err: errors.New("bad document")}

	_, err := application.NewRenderService(reader, fakeRenderer{}, writer).Run("x.json", "out.md")
	if err == nil || err.Error() != "bad document" {
		t.Fatalf("error = %v, want the reader's", err)
	}

	if writer.gotPath != "" {
		t.Error("nothing must be written when reading fails")
	}
}
