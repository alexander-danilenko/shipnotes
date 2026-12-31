package application

import (
	"fmt"

	"github.com/alexander-danilenko/shipnotes/internal/domain/notes"
)

// RenderService runs the second use case, `shipnotes render`: it reads a saved
// JSON document, renders it with a template and writes the result. It makes no
// git and no Jira calls, and computes nothing: every value, generated_at
// included, stays exactly as it was gathered. Build one with NewRenderService.
type RenderService struct {
	reader   NotesReader
	renderer notes.Renderer
	writer   Writer
}

// NewRenderService constructs the RenderService from its ports.
func NewRenderService(reader NotesReader, renderer notes.Renderer, writer Writer) *RenderService {
	return &RenderService{reader: reader, renderer: renderer, writer: writer}
}

// Run reads the document at inputPath, renders it, and writes it to
// outputPath, which the caller has already resolved. It returns where the
// notes went: a file path, or "stdout".
func (s *RenderService) Run(inputPath, outputPath string) (string, error) {
	model, err := s.reader.Read(inputPath)
	if err != nil {
		return "", err
	}

	// A template that looks up a key the document lacks fails here, so the
	// error names the document it ran on.
	text, err := s.renderer.Render(model)
	if err != nil {
		return "", fmt.Errorf("render %s: %w", inputPath, err)
	}

	return s.writer.Write(text, outputPath)
}
