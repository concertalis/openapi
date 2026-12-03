// Package conformance provides reusable checks for generated OpenAPI
// documents, so a runner or adapter can verify its own contract from its own
// test or CI step.
//
// The helpers are pure functions over values: they perform no I/O, start no
// server and import no test framework. An adapter builds a document with the
// openapi package and calls these checks; a failure is returned, never panicked.
package conformance

import (
	"bytes"
	"errors"
	"fmt"

	"github.com/concertalis/openapi"
)

// CheckDocument validates a document and renders it twice, reporting a failure
// when the two renders are not byte-identical. It is the document-level check an
// adapter runs before publishing a contract.
func CheckDocument(document openapi.Document) error {
	if err := document.Validate(); err != nil {
		return fmt.Errorf("conformance: document invalid: %w", err)
	}
	return CheckDeterminism(document)
}

// CheckDeterminism renders a document twice and reports when the bytes differ.
// A stable render is what makes a published contract reviewable.
func CheckDeterminism(document openapi.Document) error {
	first, err := document.JSON()
	if err != nil {
		return fmt.Errorf("conformance: render: %w", err)
	}
	second, err := document.JSON()
	if err != nil {
		return fmt.Errorf("conformance: render again: %w", err)
	}
	if !bytes.Equal(first, second) {
		return errors.New("conformance: JSON is not byte-stable across two renders")
	}
	return nil
}

// CheckResponse validates one observed JSON response body against the document,
// wrapping the openapi validation error with the operation and status that were
// checked.
func CheckResponse(document openapi.Document, operationID string, status int, body []byte) error {
	if err := document.ValidateResponse(operationID, status, body); err != nil {
		return fmt.Errorf("conformance: %s %d: %w", operationID, status, err)
	}
	return nil
}
