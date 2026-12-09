package config

import (
	"errors"
	"strings"
)

// ValidationError lists every problem found at one gate. Validation stops at
// the first gate that finds any, and reports all of that gate's problems at
// once so the user can fix them in one pass.
type ValidationError struct {
	Gate     Gate
	Problems []Problem
}

func (e *ValidationError) Error() string {
	parts := make([]string, 0, len(e.Problems))
	for _, problem := range e.Problems {
		parts = append(parts, problem.String())
	}

	return "config " + e.Gate.String() + " failed: " + strings.Join(parts, "; ")
}

// AsValidationError unwraps err into a *ValidationError when possible, so the
// caller can print the problems one per line.
func AsValidationError(err error) (*ValidationError, bool) {
	return errors.AsType[*ValidationError](err)
}
