package markdown

import (
	"fmt"
)

// TemplateError is a template that does not parse, with the line inside the
// template where the parser stopped.
type TemplateError struct {
	Line    int
	Message string
}

func (e *TemplateError) Error() string {
	return fmt.Sprintf("template line %d: %s", e.Line, e.Message)
}
