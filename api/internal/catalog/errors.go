package catalog

import (
	"errors"
	"fmt"
	"strings"
)

// ErrNotFound is a sentinel error: callers compare with errors.Is.
var ErrNotFound = errors.New("product not found")

// FieldError describes one invalid field.
type FieldError struct {
	Field   string
	Message string
}

// ValidationError is a custom error type: callers extract it with errors.As
// to read the individual fields (for example, to build an HTTP 422 response).
type ValidationError struct {
	Fields []FieldError
}

// Error makes *ValidationError satisfy the built-in error interface. It takes
// no arguments and returns every field problem joined into one message.
func (e *ValidationError) Error() string {
	parts := make([]string, len(e.Fields))
	for i, f := range e.Fields {
		parts[i] = fmt.Sprintf("%s %s", f.Field, f.Message)
	}
	return "validation failed: " + strings.Join(parts, "; ")
}
