package openapi

import (
	"bytes"
	"encoding/json/jsontext"
	"fmt"
	"strings"

	"github.com/concertalis/jsonetto"
)

// JSON renders the document as stable, ordered OpenAPI 3.1.0 JSON.
//
// The top-level order is openapi, info, paths, components. Operations follow
// registry order, parameters and responses follow declaration order, properties
// follow declaration order and components follow declaration order. The encoder
// walks jsonetto objects and never iterates a Go map, so the same document
// produces the same bytes on every run and platform.
func (d Document) JSON() ([]byte, error) {
	if err := d.Validate(); err != nil {
		return nil, err
	}
	var builder jsonBuilder
	root := builder.document(d)
	if builder.err != nil {
		return nil, fmt.Errorf("openapi: render document: %w", builder.err)
	}

	var buffer bytes.Buffer
	encoder := jsontext.NewEncoder(&buffer, jsontext.WithIndent("  "))
	if err := writeJSONValue(encoder, root); err != nil {
		return nil, fmt.Errorf("openapi: render document: %w", err)
	}
	return buffer.Bytes(), nil
}

// jsonBuilder accumulates the first jsonetto error instead of threading an
// error through every nested object.
type jsonBuilder struct {
	err error
}

func (b *jsonBuilder) object() *jsonetto.Object[any] {
	return jsonetto.NewObject[any]()
}

func (b *jsonBuilder) set(object *jsonetto.Object[any], key string, value any) {
	if b.err == nil {
		b.err = object.Set(key, value)
	}
}

func (b *jsonBuilder) document(document Document) *jsonetto.Object[any] {
	root := b.object()
	b.set(root, "openapi", document.OpenAPI.String())
	b.set(root, "info", b.info(document.Info))

	paths := b.object()
	pathValues := make(map[string]*jsonetto.Object[any], len(document.Operations))
	for _, operation := range document.Operations {
		pathValue, ok := pathValues[operation.Path]
		if !ok {
			pathValue = b.object()
			pathValues[operation.Path] = pathValue
			b.set(paths, operation.Path, pathValue)
		}
		b.set(pathValue, strings.ToLower(operation.Method.String()), b.operation(operation))
	}
	b.set(root, "paths", paths)

	schemas := b.object()
	for _, component := range document.Components {
		b.set(schemas, component.Name, b.schema(component.Schema))
	}
	components := b.object()
	b.set(components, "schemas", schemas)
	b.set(root, "components", components)
	return root
}

func (b *jsonBuilder) info(info Info) *jsonetto.Object[any] {
	value := b.object()
	b.set(value, "title", info.Title)
	if info.Description != "" {
		b.set(value, "description", info.Description)
	}
	b.set(value, "version", info.Version.String())
	return value
}

func (b *jsonBuilder) operation(operation Operation) *jsonetto.Object[any] {
	value := b.object()
	b.set(value, "operationId", operation.ID)
	if operation.Summary != "" {
		b.set(value, "summary", operation.Summary)
	}
	if operation.Deprecated {
		b.set(value, "deprecated", true)
	}
	if len(operation.Parameters) > 0 {
		parameters := make([]any, 0, len(operation.Parameters))
		for _, parameter := range operation.Parameters {
			entry := b.object()
			b.set(entry, "name", parameter.Name)
			b.set(entry, "in", parameter.In.String())
			b.set(entry, "required", parameter.Required)
			b.set(entry, "schema", b.schema(parameter.Schema))
			parameters = append(parameters, entry)
		}
		b.set(value, "parameters", parameters)
	}
	if len(operation.Request) > 0 {
		body := b.object()
		b.set(body, "required", true)
		b.set(body, "content", b.mediaTypes(operation.Request))
		b.set(value, "requestBody", body)
	}
	responses := b.object()
	for _, response := range operation.Responses {
		entry := b.object()
		b.set(entry, "description", response.Description)
		if len(response.Content) > 0 {
			b.set(entry, "content", b.mediaTypes(response.Content))
		}
		b.set(responses, itoa(response.Status), entry)
	}
	b.set(value, "responses", responses)
	if len(operation.Security) > 0 {
		security := make([]any, 0, len(operation.Security))
		for _, requirement := range operation.Security {
			entry := b.object()
			scopes := make([]any, 0, len(requirement.Scopes))
			for _, scope := range requirement.Scopes {
				scopes = append(scopes, scope)
			}
			b.set(entry, requirement.Scheme, scopes)
			security = append(security, entry)
		}
		b.set(value, "security", security)
	}
	return value
}

func (b *jsonBuilder) mediaTypes(media []MediaType) *jsonetto.Object[any] {
	content := b.object()
	for _, entry := range media {
		value := b.object()
		b.set(value, "schema", b.schema(entry.Schema))
		if len(entry.Example) > 0 {
			b.set(value, "example", entry.Example.Clone())
		}
		b.set(content, entry.Type, value)
	}
	return content
}

func (b *jsonBuilder) schema(schema Schema) *jsonetto.Object[any] {
	value := b.object()
	switch schema.Kind {
	case SchemaReference:
		if !schema.Nullable {
			b.set(value, "$ref", "#/components/schemas/"+schema.Ref)
			return value
		}
		reference := b.object()
		b.set(reference, "$ref", "#/components/schemas/"+schema.Ref)
		null := b.object()
		b.set(null, "type", "null")
		b.set(value, "anyOf", []any{reference, null})
		return value
	case SchemaUnknown:
		// The empty schema is the explicit "not described" marker.
		return value
	case SchemaObject:
		b.set(value, "type", typeValue(schema))
		properties := b.object()
		for _, property := range schema.Properties {
			b.set(properties, property.Name, b.schema(property.Schema))
		}
		b.set(value, "properties", properties)
		if len(schema.Required) > 0 {
			required := make([]any, 0, len(schema.Required))
			for _, name := range schema.Required {
				required = append(required, name)
			}
			b.set(value, "required", required)
		}
		return value
	case SchemaArray:
		b.set(value, "type", typeValue(schema))
		b.set(value, "items", b.schema(*schema.Items))
		return value
	default:
		b.set(value, "type", typeValue(schema))
		if schema.Format != "" {
			b.set(value, "format", schema.Format)
		}
		if len(schema.Enum) > 0 {
			enum := make([]any, 0, len(schema.Enum))
			for _, entry := range schema.Enum {
				enum = append(enum, entry)
			}
			b.set(value, "enum", enum)
		}
		if schema.MinLength != nil {
			b.set(value, "minLength", *schema.MinLength)
		}
		if schema.MaxLength != nil {
			b.set(value, "maxLength", *schema.MaxLength)
		}
		if schema.Pattern != "" {
			b.set(value, "pattern", schema.Pattern)
		}
		if schema.Minimum != nil {
			b.set(value, "minimum", *schema.Minimum)
		}
		if schema.Maximum != nil {
			b.set(value, "maximum", *schema.Maximum)
		}
		return value
	}
}

// typeValue renders the type keyword, widening it to an array when nullable.
func typeValue(schema Schema) any {
	name := schema.Kind.String()
	if schema.Kind == SchemaNull {
		name = "null"
	}
	if !schema.Nullable {
		return name
	}
	return []any{name, "null"}
}

// writeJSONValue serialises the tree the builder produced. Objects come from
// jsonetto, so member order is insertion order and map iteration never happens.
func writeJSONValue(encoder *jsontext.Encoder, value any) error {
	switch typed := value.(type) {
	case nil:
		return encoder.WriteToken(jsontext.Null)
	case string:
		return encoder.WriteToken(jsontext.String(typed))
	case bool:
		return encoder.WriteToken(jsontext.Bool(typed))
	case int:
		return encoder.WriteToken(jsontext.Int(int64(typed)))
	case float64:
		return encoder.WriteToken(jsontext.Float(typed))
	case []any:
		if err := encoder.WriteToken(jsontext.BeginArray); err != nil {
			return err
		}
		for _, member := range typed {
			if err := writeJSONValue(encoder, member); err != nil {
				return err
			}
		}
		return encoder.WriteToken(jsontext.EndArray)
	case *jsonetto.Object[any]:
		if err := encoder.WriteToken(jsontext.BeginObject); err != nil {
			return err
		}
		for key, member := range typed.All() {
			if err := encoder.WriteToken(jsontext.String(key)); err != nil {
				return err
			}
			if err := writeJSONValue(encoder, member); err != nil {
				return err
			}
		}
		return encoder.WriteToken(jsontext.EndObject)
	case jsontext.Value:
		return encoder.WriteValue(typed)
	default:
		return fmt.Errorf("openapi: unsupported JSON value %T", value)
	}
}
