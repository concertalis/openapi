package openapi

import (
	"encoding/json/jsontext"
	"fmt"
	"slices"
	"strings"
)

// Method is one HTTP method.
type Method string

// The eight canonical HTTP methods.
const (
	MethodGet     Method = "GET"
	MethodPost    Method = "POST"
	MethodPut     Method = "PUT"
	MethodPatch   Method = "PATCH"
	MethodDelete  Method = "DELETE"
	MethodHead    Method = "HEAD"
	MethodOptions Method = "OPTIONS"
	MethodTrace   Method = "TRACE"
)

// ParseMethod reads one canonical upper-case HTTP method. Lower-case input is
// rejected rather than silently folded.
func ParseMethod(s string) (Method, error) {
	method := Method(s)
	if err := method.Validate(); err != nil {
		return "", err
	}
	return method, nil
}

// String renders the canonical method spelling.
func (m Method) String() string { return string(m) }

// Validate rejects anything but the eight canonical methods.
func (m Method) Validate() error {
	switch m {
	case MethodGet, MethodPost, MethodPut, MethodPatch,
		MethodDelete, MethodHead, MethodOptions, MethodTrace:
		return nil
	default:
		return invalid("method", fmt.Sprintf("%q is not a canonical HTTP method", string(m)))
	}
}

// Location is where a parameter is read from.
type Location uint8

const (
	// LocationPath reads a parameter from the request path.
	LocationPath Location = iota + 1
	// LocationQuery reads a parameter from the query string.
	LocationQuery
	// LocationHeader reads a parameter from a request header.
	LocationHeader
	// LocationCookie reads a parameter from a cookie.
	LocationCookie
)

// String renders the OpenAPI location name.
func (l Location) String() string {
	switch l {
	case LocationPath:
		return "path"
	case LocationQuery:
		return "query"
	case LocationHeader:
		return "header"
	case LocationCookie:
		return "cookie"
	default:
		return "invalid"
	}
}

// Parameter is one path, query, header or cookie parameter.
type Parameter struct {
	Name     string
	Schema   Schema
	In       Location
	Required bool
}

// Validate applies the parameter rules. A path parameter is always required.
func (p Parameter) Validate() error {
	if !validIdentifier(p.Name) {
		return invalid("parameter.name", "want [A-Za-z_][A-Za-z0-9_]*")
	}
	switch p.In {
	case LocationPath, LocationQuery, LocationHeader, LocationCookie:
	default:
		return invalid("parameter.in", "want path, query, header or cookie")
	}
	if p.In == LocationPath && !p.Required {
		return invalid("parameter.required", "a path parameter is always required")
	}
	return p.Schema.Validate()
}

// MediaType binds one media type to a schema and an optional example. Example
// holds one JSON value; nil means no example is published.
type MediaType struct {
	Type    string
	Example jsontext.Value
	Schema  Schema
}

// Validate applies the media type rules. A non-empty example must be exactly
// one JSON value.
func (m MediaType) Validate() error {
	major, minor, ok := strings.Cut(m.Type, "/")
	if !ok || major == "" || minor == "" || strings.ContainsAny(m.Type, " \t") {
		return invalid("media_type", "want a bare type/subtype")
	}
	if strings.Contains(minor, "/") {
		return invalid("media_type", "want a bare type/subtype")
	}
	if len(m.Example) > 0 && !m.Example.IsValid() {
		return invalid("media_type.example", "must be one valid JSON value")
	}
	return m.Schema.Validate()
}

// clone copies the example bytes so the document owns them.
func (m MediaType) clone() MediaType {
	clone := m
	clone.Schema = m.Schema.clone()
	if m.Example != nil {
		clone.Example = m.Example.Clone()
	}
	return clone
}

// Response is one declared status response.
type Response struct {
	Description string
	Content     []MediaType
	Status      int
}

// Validate applies the response rules.
func (r Response) Validate() error {
	if r.Status < 100 || r.Status > 599 {
		return invalid("response.status", "want 100..599")
	}
	if strings.TrimSpace(r.Description) == "" {
		return invalid("response.description", "must not be empty")
	}
	seen := make(map[string]struct{}, len(r.Content))
	for i, media := range r.Content {
		if err := media.Validate(); err != nil {
			return fmt.Errorf("response.content[%d]: %w", i, err)
		}
		if _, duplicate := seen[media.Type]; duplicate {
			return invalid("response.content", fmt.Sprintf("duplicate media type %q", media.Type))
		}
		seen[media.Type] = struct{}{}
	}
	return nil
}

func (r Response) clone() Response {
	clone := r
	clone.Content = make([]MediaType, len(r.Content))
	for i, media := range r.Content {
		clone.Content[i] = media.clone()
	}
	return clone
}

// SecurityRequirement names one security scheme and the scopes it requires.
type SecurityRequirement struct {
	Scheme string
	Scopes []string
}

// Validate applies the security requirement rules.
func (s SecurityRequirement) Validate() error {
	if !validIdentifier(s.Scheme) {
		return invalid("security.scheme", "want an identifier")
	}
	seen := make(map[string]struct{}, len(s.Scopes))
	for _, scope := range s.Scopes {
		if scope == "" {
			return invalid("security.scopes", "must not contain an empty scope")
		}
		if _, duplicate := seen[scope]; duplicate {
			return invalid("security.scopes", fmt.Sprintf("duplicate scope %q", scope))
		}
		seen[scope] = struct{}{}
	}
	return nil
}

func (s SecurityRequirement) clone() SecurityRequirement {
	return SecurityRequirement{Scheme: s.Scheme, Scopes: slices.Clone(s.Scopes)}
}

// Operation is one route projected into an OpenAPI operation.
type Operation struct {
	ID         string
	Method     Method
	Path       string
	Summary    string
	Parameters []Parameter
	Request    []MediaType
	Responses  []Response
	Security   []SecurityRequirement
	Deprecated bool
}

// Validate applies the operation rules, including path-parameter agreement.
func (o Operation) Validate() error {
	if !validComponentName(o.ID) {
		return invalid("operation.id", "want [A-Za-z][A-Za-z0-9_.-]* and at most 128 bytes")
	}
	if err := o.Method.Validate(); err != nil {
		return err
	}
	if !strings.HasPrefix(o.Path, "/") {
		return invalid("operation.path", "must start with /")
	}
	if strings.ContainsAny(o.Path, " ?#") {
		return invalid("operation.path", "must not contain a space, query or fragment")
	}

	pathNames, err := pathParameters(o.Path)
	if err != nil {
		return err
	}

	parameterKeys := make(map[string]struct{}, len(o.Parameters))
	declaredPath := make(map[string]struct{})
	for i, parameter := range o.Parameters {
		if err := parameter.Validate(); err != nil {
			return fmt.Errorf("operation.parameters[%d]: %w", i, err)
		}
		key := parameter.Name + "\x00" + parameter.In.String()
		if _, duplicate := parameterKeys[key]; duplicate {
			return invalid("operation.parameters", fmt.Sprintf("duplicate %s parameter %q", parameter.In, parameter.Name))
		}
		parameterKeys[key] = struct{}{}
		if parameter.In == LocationPath {
			declaredPath[parameter.Name] = struct{}{}
		}
	}

	for _, name := range pathNames {
		if _, ok := declaredPath[name]; !ok {
			return invalid("operation.path", fmt.Sprintf("path parameter %q has no declaration", name))
		}
	}
	for name := range declaredPath {
		if !slices.Contains(pathNames, name) {
			return invalid("operation.parameters", fmt.Sprintf("path parameter %q does not appear in the path", name))
		}
	}

	requestTypes := make(map[string]struct{}, len(o.Request))
	for i, media := range o.Request {
		if err := media.Validate(); err != nil {
			return fmt.Errorf("operation.request[%d]: %w", i, err)
		}
		if _, duplicate := requestTypes[media.Type]; duplicate {
			return invalid("operation.request", fmt.Sprintf("duplicate media type %q", media.Type))
		}
		requestTypes[media.Type] = struct{}{}
	}

	if len(o.Responses) == 0 {
		return invalid("operation.responses", "must declare at least one response")
	}
	statuses := make(map[int]struct{}, len(o.Responses))
	for i, response := range o.Responses {
		if err := response.Validate(); err != nil {
			return fmt.Errorf("operation.responses[%d]: %w", i, err)
		}
		if _, duplicate := statuses[response.Status]; duplicate {
			return invalid("operation.responses", fmt.Sprintf("duplicate status %d", response.Status))
		}
		statuses[response.Status] = struct{}{}
	}

	schemes := make(map[string]struct{}, len(o.Security))
	for i, requirement := range o.Security {
		if err := requirement.Validate(); err != nil {
			return fmt.Errorf("operation.security[%d]: %w", i, err)
		}
		if _, duplicate := schemes[requirement.Scheme]; duplicate {
			return invalid("operation.security", fmt.Sprintf("duplicate scheme %q", requirement.Scheme))
		}
		schemes[requirement.Scheme] = struct{}{}
	}
	return nil
}

func (o Operation) clone() Operation {
	clone := o
	clone.Parameters = make([]Parameter, len(o.Parameters))
	for i, parameter := range o.Parameters {
		clone.Parameters[i] = parameter
		clone.Parameters[i].Schema = parameter.Schema.clone()
	}
	clone.Request = make([]MediaType, len(o.Request))
	for i, media := range o.Request {
		clone.Request[i] = media.clone()
	}
	clone.Responses = make([]Response, len(o.Responses))
	for i, response := range o.Responses {
		clone.Responses[i] = response.clone()
	}
	clone.Security = make([]SecurityRequirement, len(o.Security))
	for i, requirement := range o.Security {
		clone.Security[i] = requirement.clone()
	}
	return clone
}

// Component is one named schema that other schemas can reference.
type Component struct {
	Name   string
	Schema Schema
}

// Validate applies the component rules.
func (c Component) Validate() error {
	if !validComponentName(c.Name) {
		return invalid("component.name", "want [A-Za-z][A-Za-z0-9_.-]* and at most 128 bytes")
	}
	return c.Schema.Validate()
}
