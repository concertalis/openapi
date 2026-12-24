package openapi

import (
	"fmt"
	"strconv"
	"strings"
)

// SchemaVersion is a major.minor.patch version of a shared schema.
//
// The shape matches contracts.SchemaVersion. v0.1.0 publishes it here because
// contracts has not released a package yet, and this module stays standalone
// until it does; the ADR records that decision.
type SchemaVersion struct {
	Major uint32
	Minor uint32
	Patch uint32
}

// String renders major.minor.patch in decimal.
func (v SchemaVersion) String() string {
	return strconv.FormatUint(uint64(v.Major), 10) + "." +
		strconv.FormatUint(uint64(v.Minor), 10) + "." +
		strconv.FormatUint(uint64(v.Patch), 10)
}

// Info is the document metadata.
type Info struct {
	Title       string
	Description string
	Version     SchemaVersion
}

// Validate applies the document metadata rules.
func (i Info) Validate() error {
	if strings.TrimSpace(i.Title) == "" {
		return invalid("info.title", "must not be empty")
	}
	if len(i.Title) > 256 {
		return invalid("info.title", "must be at most 256 bytes")
	}
	if i.Version == (SchemaVersion{}) {
		return invalid("info.version", "must not be zero")
	}
	return nil
}

// Document is one generated OpenAPI contract.
type Document struct {
	Operations []Operation
	Components []Component
	Info       Info
	OpenAPI    SchemaVersion
}

// openapiVersion is the only specification version v0.1.0 emits.
var openapiVersion = SchemaVersion{Major: 3, Minor: 1, Patch: 0}

// Validate applies every registry rule plus the OpenAPI version requirement, so
// a hand-built document is checked as strictly as a generated one.
func (d Document) Validate() error {
	if d.OpenAPI != openapiVersion {
		return invalid("openapi", "must be 3.1.0 in v0.1.0")
	}
	return validateRegistry(Registry{
		Info:       d.Info,
		Operations: d.Operations,
		Components: d.Components,
	})
}

// Registry is the input the generation function consumes: the metadata,
// operations and named schemas a runner already holds.
type Registry struct {
	Operations []Operation
	Components []Component
	Info       Info
}

// Validate applies the metadata, operation and component rules together.
func (r Registry) Validate() error { return validateRegistry(r) }

// clone deep-copies the registry so a generated document cannot be changed by
// later mutation of the input.
func (r Registry) clone() Registry {
	clone := Registry{Info: r.Info}
	clone.Operations = make([]Operation, len(r.Operations))
	for i, operation := range r.Operations {
		clone.Operations[i] = operation.clone()
	}
	clone.Components = make([]Component, len(r.Components))
	for i, component := range r.Components {
		clone.Components[i] = Component{Name: component.Name, Schema: component.Schema.clone()}
	}
	return clone
}

// duplicateComponentProblem explains a component name claimed twice. Two Go
// types from packages with the same last name share one package-qualified name
// and land here when both are added.
func duplicateComponentProblem(name string) string {
	return fmt.Sprintf(
		"duplicate component name %q: schema-name collision between two schemas or Go types from packages with the same last name",
		name,
	)
}

func validateRegistry(registry Registry) error {
	if err := registry.Info.Validate(); err != nil {
		return err
	}

	operationIDs := make(map[string]struct{}, len(registry.Operations))
	operationKeys := make(map[operationKey]struct{}, len(registry.Operations))
	for i, operation := range registry.Operations {
		if err := operation.Validate(); err != nil {
			return fmt.Errorf("operations[%d]: %w", i, err)
		}
		if _, duplicate := operationIDs[operation.ID]; duplicate {
			return invalid("operations", fmt.Sprintf("duplicate operation id %q", operation.ID))
		}
		operationIDs[operation.ID] = struct{}{}
		key := operationKey{method: operation.Method, path: operation.Path}
		if _, duplicate := operationKeys[key]; duplicate {
			return invalid("operations", fmt.Sprintf("duplicate route %s %s", operation.Method, operation.Path))
		}
		operationKeys[key] = struct{}{}
	}

	components := make(map[string]Component, len(registry.Components))
	for i, component := range registry.Components {
		if err := component.Validate(); err != nil {
			return fmt.Errorf("components[%d]: %w", i, err)
		}
		if _, duplicate := components[component.Name]; duplicate {
			return invalid(
				fmt.Sprintf("components[%d].name", i),
				duplicateComponentProblem(component.Name),
			)
		}
		components[component.Name] = component
	}

	references := make(map[string]struct{})
	for _, operation := range registry.Operations {
		for _, parameter := range operation.Parameters {
			parameter.Schema.collectReferences(references)
		}
		for _, media := range operation.Request {
			media.Schema.collectReferences(references)
		}
		for _, response := range operation.Responses {
			for _, media := range response.Content {
				media.Schema.collectReferences(references)
			}
		}
	}
	for _, component := range registry.Components {
		component.Schema.collectReferences(references)
	}
	for name := range references {
		if _, ok := components[name]; !ok {
			return invalid("schema.ref", fmt.Sprintf("component %q is not declared", name))
		}
	}
	return nil
}

// operationKey matches operations between two documents.
type operationKey struct {
	method Method
	path   string
}

// Generate validates a registry, freezes it into a document and publishes the
// OpenAPI 3.1.0 version. It performs no I/O.
func Generate(registry Registry) (Document, error) {
	if err := registry.Validate(); err != nil {
		return Document{}, err
	}
	frozen := registry.clone()
	document := Document{
		OpenAPI:    openapiVersion,
		Info:       frozen.Info,
		Operations: frozen.Operations,
		Components: frozen.Components,
	}
	if err := document.Validate(); err != nil {
		return Document{}, err
	}
	return document, nil
}
