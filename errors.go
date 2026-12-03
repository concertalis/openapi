package openapi

import "errors"

// ErrInvalid is wrapped by every value that fails validation.
var ErrInvalid = errors.New("openapi: invalid value")

// ValidationError describes one malformed value. Field names the offending
// part of the input and Problem states the rule it broke.
type ValidationError struct {
	Field   string
	Problem string
}

// Error renders one line: openapi: invalid <field>: <problem>.
func (e *ValidationError) Error() string {
	if e.Field == "" {
		return "openapi: invalid: " + e.Problem
	}
	return "openapi: invalid " + e.Field + ": " + e.Problem
}

// Unwrap exposes ErrInvalid so callers can test with errors.Is.
func (e *ValidationError) Unwrap() error { return ErrInvalid }

// invalid builds the validation error every validator returns.
func invalid(field, problem string) error {
	return &ValidationError{Field: field, Problem: problem}
}
