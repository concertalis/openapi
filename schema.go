package openapi

import (
	"fmt"
	"math"
	"slices"
	"strconv"
	"unicode/utf8"
)

// SchemaKind is the JSON type a schema describes.
type SchemaKind uint8

const (
	// SchemaObject is a JSON object with ordered properties.
	SchemaObject SchemaKind = iota + 1
	// SchemaArray is a JSON array with exactly one item schema.
	SchemaArray
	// SchemaString is a JSON string.
	SchemaString
	// SchemaInteger is a JSON integer.
	SchemaInteger
	// SchemaNumber is a JSON number.
	SchemaNumber
	// SchemaBoolean is a JSON boolean.
	SchemaBoolean
	// SchemaNull is the JSON null value.
	SchemaNull
	// SchemaReference names a declared component.
	SchemaReference
	// SchemaUnknown says the value is not described. It is never a promise that
	// an arbitrary response is safe.
	SchemaUnknown
)

// String renders the JSON type name used in the generated document.
func (k SchemaKind) String() string {
	switch k {
	case SchemaObject:
		return "object"
	case SchemaArray:
		return "array"
	case SchemaString:
		return "string"
	case SchemaInteger:
		return "integer"
	case SchemaNumber:
		return "number"
	case SchemaBoolean:
		return "boolean"
	case SchemaNull:
		return "null"
	case SchemaReference:
		return "reference"
	case SchemaUnknown:
		return "unknown"
	default:
		return "invalid"
	}
}

// Property is one ordered object property.
type Property struct {
	Name   string
	Schema Schema
}

// Schema describes the JSON Schema 2020-12 subset this module emits: an object
// with ordered properties, an array with one item schema, the five scalar JSON
// types, a named component reference and an explicit unknown marker.
//
// MinLength, MaxLength, Pattern, Minimum and Maximum are optional keywords.
// Nil bounds and an empty Pattern mean no constraint, so a bound of zero stays
// distinct from an absent one.
type Schema struct {
	Items      *Schema
	MinLength  *int
	MaxLength  *int
	Minimum    *float64
	Maximum    *float64
	Ref        string
	Format     string
	Pattern    string
	Properties []Property
	Required   []string
	Enum       []string
	Kind       SchemaKind
	Nullable   bool
}

// IsZero reports the zero value, which names no kind and describes nothing.
func (s Schema) IsZero() bool { return s.Kind == 0 }

// Validate applies the schema subset rules. It reports the first broken rule as
// a *ValidationError wrapping ErrInvalid.
func (s Schema) Validate() error {
	if field := s.constraintField(); field != "" && s.Kind != SchemaString && s.Kind != SchemaInteger && s.Kind != SchemaNumber {
		return invalid("schema."+field, fmt.Sprintf("%s is not defined for %s", field, s.Kind))
	}
	switch s.Kind {
	case SchemaObject:
		if s.Ref != "" || s.Items != nil || s.Format != "" || len(s.Enum) > 0 {
			return invalid("schema", "an object schema carries only properties and required")
		}
		names := make(map[string]struct{}, len(s.Properties))
		for i, property := range s.Properties {
			if !validJSONName(property.Name) {
				return invalid("schema.properties", fmt.Sprintf("property %d is not a valid name", i))
			}
			if _, duplicate := names[property.Name]; duplicate {
				return invalid("schema.properties", fmt.Sprintf("duplicate property %q", property.Name))
			}
			names[property.Name] = struct{}{}
			if err := property.Schema.Validate(); err != nil {
				return fmt.Errorf("schema.properties[%d]: %w", i, err)
			}
		}
		required := make(map[string]struct{}, len(s.Required))
		for _, name := range s.Required {
			if _, ok := names[name]; !ok {
				return invalid("schema.required", fmt.Sprintf("%q is not a declared property", name))
			}
			if _, duplicate := required[name]; duplicate {
				return invalid("schema.required", fmt.Sprintf("duplicate required name %q", name))
			}
			required[name] = struct{}{}
		}
	case SchemaArray:
		if s.Ref != "" || len(s.Properties) > 0 || len(s.Required) > 0 || s.Format != "" || len(s.Enum) > 0 {
			return invalid("schema", "an array schema carries only items")
		}
		if s.Items == nil {
			return invalid("schema.items", "an array schema requires an item schema")
		}
		if err := s.Items.Validate(); err != nil {
			return fmt.Errorf("schema.items: %w", err)
		}
	case SchemaReference:
		if !validComponentName(s.Ref) {
			return invalid("schema.ref", "want a declared component name")
		}
		if len(s.Properties) > 0 || s.Items != nil || len(s.Required) > 0 ||
			s.Format != "" || len(s.Enum) > 0 || s.Nullable {
			return invalid("schema", "a reference schema carries only ref")
		}
	case SchemaUnknown:
		if s.Ref != "" || s.Format != "" || len(s.Properties) > 0 || s.Items != nil ||
			len(s.Required) > 0 || s.Nullable || len(s.Enum) > 0 {
			return invalid("schema", "an unknown schema carries no claim")
		}
	case SchemaString, SchemaInteger, SchemaNumber, SchemaBoolean, SchemaNull:
		if s.Ref != "" || s.Items != nil || len(s.Properties) > 0 || len(s.Required) > 0 {
			return invalid("schema", "a scalar schema carries only format, enum, keywords and nullable")
		}
		if s.Format != "" && (s.Kind == SchemaBoolean || s.Kind == SchemaNull) {
			return invalid("schema.format", fmt.Sprintf("format is not defined for %s", s.Kind))
		}
		if len(s.Enum) > 0 && s.Kind != SchemaString {
			return invalid("schema.enum", fmt.Sprintf("enum is only defined for string, not %s", s.Kind))
		}
		values := make(map[string]struct{}, len(s.Enum))
		for _, value := range s.Enum {
			if _, duplicate := values[value]; duplicate {
				return invalid("schema.enum", fmt.Sprintf("duplicate value %q", value))
			}
			values[value] = struct{}{}
		}
		if err := s.validateKeywords(); err != nil {
			return err
		}
	default:
		return invalid("schema.kind", "must be a known schema kind")
	}
	return nil
}

// constraintField names the first keyword constraint present on the schema.
func (s Schema) constraintField() string {
	switch {
	case s.MinLength != nil:
		return "minLength"
	case s.MaxLength != nil:
		return "maxLength"
	case s.Pattern != "":
		return "pattern"
	case s.Minimum != nil:
		return "minimum"
	case s.Maximum != nil:
		return "maximum"
	default:
		return ""
	}
}

// validateKeywords checks the scalar keyword constraints and their bounds.
func (s Schema) validateKeywords() error {
	switch s.Kind {
	case SchemaString:
		if s.Minimum != nil {
			return invalid("schema.minimum", "minimum is only defined for integer and number")
		}
		if s.Maximum != nil {
			return invalid("schema.maximum", "maximum is only defined for integer and number")
		}
		if s.MinLength != nil && *s.MinLength < 0 {
			return invalid("schema.minLength", "must not be negative")
		}
		if s.MaxLength != nil && *s.MaxLength < 0 {
			return invalid("schema.maxLength", "must not be negative")
		}
		if s.MinLength != nil && s.MaxLength != nil && *s.MinLength > *s.MaxLength {
			return invalid("schema.maxLength", "must be at least minLength")
		}
		if s.Pattern != "" && !safePattern(s.Pattern) {
			return invalid("schema.pattern", "must be a non-empty pattern with the same meaning in Go and JSON Schema")
		}
	case SchemaInteger, SchemaNumber:
		if s.MinLength != nil {
			return invalid("schema.minLength", "minLength is only defined for string")
		}
		if s.MaxLength != nil {
			return invalid("schema.maxLength", "maxLength is only defined for string")
		}
		if s.Pattern != "" {
			return invalid("schema.pattern", "pattern is only defined for string")
		}
		if s.Minimum != nil && (math.IsNaN(*s.Minimum) || math.IsInf(*s.Minimum, 0)) {
			return invalid("schema.minimum", "must be a finite number")
		}
		if s.Maximum != nil && (math.IsNaN(*s.Maximum) || math.IsInf(*s.Maximum, 0)) {
			return invalid("schema.maximum", "must be a finite number")
		}
		if s.Minimum != nil && s.Maximum != nil && *s.Minimum > *s.Maximum {
			return invalid("schema.maximum", "must be at least minimum")
		}
	case SchemaBoolean, SchemaNull:
		if field := s.constraintField(); field != "" {
			return invalid("schema."+field, fmt.Sprintf("%s is not defined for %s", field, s.Kind))
		}
	}
	return nil
}

// collectReferences adds every component name the schema references.
func (s Schema) collectReferences(out map[string]struct{}) {
	if s.Kind == SchemaReference {
		out[s.Ref] = struct{}{}
		return
	}
	for _, property := range s.Properties {
		property.Schema.collectReferences(out)
	}
	if s.Items != nil {
		s.Items.collectReferences(out)
	}
}

// clone deep-copies a schema so a generated document cannot observe later
// mutation of the registry that produced it.
func (s Schema) clone() Schema {
	clone := s
	if s.Items != nil {
		items := s.Items.clone()
		clone.Items = &items
	}
	clone.Properties = make([]Property, len(s.Properties))
	for i, property := range s.Properties {
		clone.Properties[i] = Property{Name: property.Name, Schema: property.Schema.clone()}
	}
	clone.Required = slices.Clone(s.Required)
	clone.Enum = slices.Clone(s.Enum)
	if s.MinLength != nil {
		value := *s.MinLength
		clone.MinLength = &value
	}
	if s.MaxLength != nil {
		value := *s.MaxLength
		clone.MaxLength = &value
	}
	if s.Minimum != nil {
		value := *s.Minimum
		clone.Minimum = &value
	}
	if s.Maximum != nil {
		value := *s.Maximum
		clone.Maximum = &value
	}
	return clone
}

// validComponentName matches [A-Za-z][A-Za-z0-9_.-]* and is at most 128 bytes.
func validComponentName(s string) bool {
	if s == "" || len(s) > 128 {
		return false
	}
	for i, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z':
		case i > 0 && r >= '0' && r <= '9':
		case i > 0 && (r == '.' || r == '_' || r == '-'):
		default:
			return false
		}
	}
	return true
}

// validIdentifier matches [A-Za-z_][A-Za-z0-9_]*.
func validIdentifier(s string) bool {
	if s == "" {
		return false
	}
	for i, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r == '_':
		case i > 0 && r >= '0' && r <= '9':
		default:
			return false
		}
	}
	return true
}

// validJSONName accepts any non-empty UTF-8 string, because JSON object member
// names are not identifiers. Order and uniqueness are enforced separately.
func validJSONName(s string) bool {
	return s != "" && utf8.ValidString(s)
}

// pathParameters returns the {name} segments of a path in order.
func pathParameters(path string) ([]string, error) {
	var names []string
	for i := 0; i < len(path); i++ {
		if path[i] == '}' {
			return nil, invalid("operation.path", "unmatched } in path")
		}
		if path[i] != '{' {
			continue
		}
		end := indexByteFrom(path, i+1, '}')
		if end < 0 {
			return nil, invalid("operation.path", "unclosed { in path")
		}
		name := path[i+1 : end]
		if !validIdentifier(name) {
			return nil, invalid("operation.path", fmt.Sprintf("%q is not a valid parameter name", name))
		}
		names = append(names, name)
		i = end
	}
	return names, nil
}

func indexByteFrom(s string, from int, b byte) int {
	for i := from; i < len(s); i++ {
		if s[i] == b {
			return i
		}
	}
	return -1
}

// Itoa is a local alias that keeps diff path building readable.
func itoa(n int) string { return strconv.Itoa(n) }
