package openapi

import (
	"errors"
	"fmt"
)

// ErrIncompatible is wrapped by a report that contains a breaking change.
var ErrIncompatible = errors.New("openapi: incompatible change")

// ChangeKind classifies one difference.
type ChangeKind uint8

const (
	// ChangeAdded means the value exists only in the next document.
	ChangeAdded ChangeKind = iota + 1
	// ChangeRemoved means the value exists only in the old document.
	ChangeRemoved
	// ChangeModified means both documents carry the value and it differs.
	ChangeModified
)

// String renders the change kind.
func (k ChangeKind) String() string {
	switch k {
	case ChangeAdded:
		return "added"
	case ChangeRemoved:
		return "removed"
	case ChangeModified:
		return "modified"
	default:
		return "invalid"
	}
}

// Compatibility is the verdict for one change.
type Compatibility uint8

const (
	// Compatible means an existing client keeps working.
	Compatible Compatibility = iota + 1
	// Breaking means an existing client can no longer rely on the contract.
	Breaking
)

// String renders the verdict.
func (c Compatibility) String() string {
	switch c {
	case Compatible:
		return "compatible"
	case Breaking:
		return "breaking"
	default:
		return "invalid"
	}
}

// Change is one difference between two documents. Path is a dotted path over
// the generated document, for example paths./users.post.parameters.query.limit
// or components.User.properties.email.
type Change struct {
	Path          string
	Message       string
	Kind          ChangeKind
	Compatibility Compatibility
}

// Report is the result of a diff.
type Report struct {
	Changes []Change
}

// Breaking returns only the breaking changes, in document order.
func (r Report) Breaking() []Change {
	var breaking []Change
	for _, change := range r.Changes {
		if change.Compatibility == Breaking {
			breaking = append(breaking, change)
		}
	}
	return breaking
}

// IsCompatible reports whether the report contains no breaking change.
func (r Report) IsCompatible() bool { return len(r.Breaking()) == 0 }

// Err returns nil for a compatible report, otherwise an *IncompatibleError
// carrying the breaking changes.
func (r Report) Err() error {
	breaking := r.Breaking()
	if len(breaking) == 0 {
		return nil
	}
	return &IncompatibleError{Changes: breaking}
}

// IncompatibleError is the batch form of a breaking report. It is not a
// validation failure: both documents may be valid and the change still breaks
// clients.
type IncompatibleError struct {
	Changes []Change
}

// Error names the count and the first breaking path.
func (e *IncompatibleError) Error() string {
	if len(e.Changes) == 0 {
		return "openapi: incompatible change"
	}
	return fmt.Sprintf("openapi: %d breaking change(s); first: %s",
		len(e.Changes), e.Changes[0].Path)
}

// Unwrap exposes ErrIncompatible so callers can test with errors.Is.
func (e *IncompatibleError) Unwrap() error { return ErrIncompatible }
