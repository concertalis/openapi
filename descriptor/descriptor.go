// Package descriptor exports the OpenAPI nodes the intelligence graph ingests.
//
// A descriptor is a plain value built from a generated Document or from the
// http route descriptors it was generated from. It carries the four fields
// specification §12.1 requires of every node — a stable kind-prefixed ID, a
// kind, a schema version and a source span — plus the evidence category that
// says how the claim was established. Building a descriptor runs no constructor,
// starts no server and reads no file.
//
// The schema version and source span come from contracts. The node kinds are the
// ones intelligence publishes for this layer: route and DTO. They are referenced
// by name rather than imported, so this package does not depend on the graph
// library.
package descriptor

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"strings"

	"github.com/concertalis/contracts"
	httpx "github.com/concertalis/http"
	"github.com/concertalis/openapi"
)

// SchemaVersion is the version of the descriptor vocabulary every descriptor
// carries. It is a value, not a pointer; treat it as read-only.
var SchemaVersion = contracts.SchemaVersion{Major: 1}

// Kind is an intelligence node kind.
type Kind string

// The node kinds this package emits. Their spellings are the ones
// intelligence.NodeRoute and intelligence.NodeDTO render, and both names appear
// in ../intelligence/docs/adr/0001-public-contract.md.
const (
	// KindRoute is a registered HTTP route. It matches intelligence's
	// NodeRoute ("route").
	KindRoute Kind = "route"
	// KindDTO is a named schema component. It matches intelligence's
	// NodeDTO ("DTO").
	KindDTO Kind = "DTO"
)

// Evidence is the confidence category of a descriptor, using the five names
// specification §12.1 fixes.
type Evidence string

// The confidence categories, in the order §12.1 lists them. A descriptor built
// from a registration is Declared: a registration is a claim until an analyzer
// proves the handler and DTO resolve.
const (
	EvidenceVerifiedStatic  Evidence = "verified static"
	EvidenceDeclared        Evidence = "declared"
	EvidenceObservedRuntime Evidence = "observed runtime"
	EvidenceInferred        Evidence = "inferred"
	EvidenceUnknown         Evidence = "unknown"
)

// Descriptor is one intelligence node emitted for an OpenAPI document.
type Descriptor struct {
	ID            string
	Kind          Kind
	Name          string
	Evidence      Evidence
	Source        contracts.SourceSpan
	SchemaVersion contracts.SchemaVersion
}

// FromDocument emits one route descriptor per operation and one DTO descriptor
// per named component, in document order. The document is validated first, so a
// descriptor is never built from a document the generator would reject.
func FromDocument(document openapi.Document) ([]Descriptor, error) {
	if err := document.Validate(); err != nil {
		return nil, fmt.Errorf("descriptor: document: %w", err)
	}
	// Every operation has an empty source span: the document is a value, and
	// this function does not invent a location.
	spans := make([]contracts.SourceSpan, len(document.Operations))
	return build(document, spans)
}

// FromRoutes emits the same descriptors as FromDocument, but takes the source
// span of each route from the http route descriptor it was generated from.
// Routes are matched by name; an operation with no matching descriptor keeps an
// empty span. A descriptor for a DTO still has no location, because a component
// is not a Go declaration the generator can point at.
func FromRoutes(document openapi.Document, routes []httpx.RouteDescriptor) ([]Descriptor, error) {
	if err := document.Validate(); err != nil {
		return nil, fmt.Errorf("descriptor: document: %w", err)
	}
	byName := make(map[string]contracts.SourceSpan, len(routes))
	for _, route := range routes {
		if route.Name != "" {
			byName[route.Name] = spanFromRange(route.Source)
		}
	}
	spans := make([]contracts.SourceSpan, len(document.Operations))
	for i, operation := range document.Operations {
		if source, ok := byName[operation.ID]; ok {
			spans[i] = source
		}
	}
	return build(document, spans)
}

// build assembles the descriptors. An ID is the node kind lowercased, a colon,
// then the name verbatim: route:users.list, dto:User. Nothing is case-folded, so
// two names differing only in case stay two nodes; two identical names would
// still be a duplicate ID, which is a broken graph rather than a warning.
func build(document openapi.Document, routeSpans []contracts.SourceSpan) ([]Descriptor, error) {
	descriptors := make([]Descriptor, 0, len(document.Operations)+len(document.Components))
	seen := make(map[string]struct{}, cap(descriptors))

	appendDescriptor := func(kind Kind, name string, span contracts.SourceSpan) error {
		id, err := nodeID(kind, name)
		if err != nil {
			return fmt.Errorf("descriptor: %s %q: %w", kind, name, err)
		}
		if _, duplicate := seen[id]; duplicate {
			return fmt.Errorf("descriptor: duplicate id %q", id)
		}
		seen[id] = struct{}{}
		descriptors = append(descriptors, Descriptor{
			SchemaVersion: SchemaVersion,
			ID:            id,
			Kind:          kind,
			Name:          name,
			Source:        span,
			Evidence:      EvidenceDeclared,
		})
		return nil
	}

	for i, operation := range document.Operations {
		if err := appendDescriptor(KindRoute, operation.ID, routeSpans[i]); err != nil {
			return nil, err
		}
	}
	for _, component := range document.Components {
		if err := appendDescriptor(KindDTO, component.Name, contracts.SourceSpan{}); err != nil {
			return nil, err
		}
	}
	return descriptors, nil
}

// spanFromRange adapts the http source range onto the contracts span.
func spanFromRange(source httpx.SourceRange) contracts.SourceSpan {
	return contracts.SourceSpan{
		File:        source.File,
		StartLine:   source.StartLine,
		StartColumn: source.StartColumn,
		EndLine:     source.EndLine,
		EndColumn:   source.EndColumn,
	}
}

// nodeID builds <kind-prefix>:<subject>. The subject is used verbatim, which is
// what keeps a component named User apart from one named user; a name with
// whitespace around it is refused because the graph cannot show the difference.
func nodeID(kind Kind, subject string) (string, error) {
	if subject == "" || subject != strings.TrimSpace(subject) {
		return "", errors.New("want a non-empty name without surrounding whitespace")
	}
	return kindPrefix(kind) + ":" + subject, nil
}

// kindPrefix is the node kind lowercased with spaces replaced by hyphens, so
// intelligence's "DTO" becomes "dto" and "config key" would become "config-key".
func kindPrefix(kind Kind) string {
	return strings.ReplaceAll(strings.ToLower(string(kind)), " ", "-")
}

// validateID checks that an ID names the kind the descriptor claims and carries
// a subject. Splitting at the first colon is the rule container ADR 0003 §4
// states; nothing after it is read as structure.
func validateID(id string, kind Kind) error {
	prefix, subject, ok := strings.Cut(id, ":")
	if !ok {
		return errors.New("want <kind>:<subject>")
	}
	if want := kindPrefix(kind); prefix != want {
		return fmt.Errorf("prefix %q is not %q for kind %q", prefix, want, kind)
	}
	if strings.TrimSpace(subject) == "" {
		return errors.New("want a subject after the kind prefix")
	}
	return nil
}

// Validate checks that a hand-built descriptor carries every required field and
// that its ID names the kind it claims.
func (d Descriptor) Validate() error {
	if err := d.SchemaVersion.Validate(); err != nil {
		return fmt.Errorf("descriptor: schema_version: %w", err)
	}
	switch d.Kind {
	case KindRoute, KindDTO:
	default:
		return fmt.Errorf("descriptor: kind: unknown node kind %q", d.Kind)
	}
	if err := validateID(d.ID, d.Kind); err != nil {
		return fmt.Errorf("descriptor: id: %w", err)
	}
	if strings.TrimSpace(d.Name) == "" {
		return errors.New("descriptor: name: must not be empty")
	}
	if err := d.Source.Validate(); err != nil {
		return fmt.Errorf("descriptor: source: %w", err)
	}
	switch d.Evidence {
	case EvidenceVerifiedStatic, EvidenceDeclared, EvidenceObservedRuntime, EvidenceInferred, EvidenceUnknown:
	default:
		return fmt.Errorf("descriptor: evidence: unknown category %q", d.Evidence)
	}
	return nil
}

// JSON renders descriptors as one ordered JSON array.
//
// Field order is fixed, descriptors follow the caller's order and the encoder
// never iterates a Go map, so the same input produces the same bytes on every
// run and platform. The contracts values marshal themselves, and a major-only
// schema version is the number 1.
func JSON(descriptors []Descriptor) ([]byte, error) {
	var buffer bytes.Buffer
	encoder := jsontext.NewEncoder(&buffer, jsontext.WithIndent("  "))
	if err := encoder.WriteToken(jsontext.BeginArray); err != nil {
		return nil, fmt.Errorf("descriptor: render: %w", err)
	}
	for _, descriptor := range descriptors {
		if err := descriptor.Validate(); err != nil {
			return nil, err
		}
		if err := encoder.WriteToken(jsontext.BeginObject); err != nil {
			return nil, fmt.Errorf("descriptor: render: %w", err)
		}
		fields := []struct {
			value any
			name  string
		}{
			{descriptor.SchemaVersion, "schema_version"},
			{descriptor.ID, "id"},
			{descriptor.Kind, "kind"},
			{descriptor.Name, "name"},
			{descriptor.Source, "source"},
			{descriptor.Evidence, "evidence"},
		}
		for _, field := range fields {
			if err := writeField(encoder, field.name, field.value); err != nil {
				return nil, fmt.Errorf("descriptor: render: %w", err)
			}
		}
		if err := encoder.WriteToken(jsontext.EndObject); err != nil {
			return nil, fmt.Errorf("descriptor: render: %w", err)
		}
	}
	if err := encoder.WriteToken(jsontext.EndArray); err != nil {
		return nil, fmt.Errorf("descriptor: render: %w", err)
	}
	return buffer.Bytes(), nil
}

// writeField writes one object member. The value is marshalled by the standard
// library, so contracts values keep their own wire form.
func writeField(encoder *jsontext.Encoder, name string, value any) error {
	if err := encoder.WriteToken(jsontext.String(name)); err != nil {
		return err
	}
	data, err := json.Marshal(value)
	if err != nil {
		return err
	}
	return encoder.WriteValue(jsontext.Value(data))
}
