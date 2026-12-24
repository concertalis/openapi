package openapi

import (
	"encoding/json/v2"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strconv"
	"unicode/utf8"
)

// ValidateResponse checks one observed response body against the document.
//
// It validates the document, looks up the operation by ID and the response by
// status, selects the application/json media type, decodes the body with
// encoding/json/v2 and checks the value against the schema, resolving component
// references. A SchemaUnknown accepts any value: the response was not proven
// against a contract, and this method does not claim otherwise.
//
// This is a syntactic check of one observed response. It is not a proof that
// every handler returns a conforming body.
func (d Document) ValidateResponse(operationID string, status int, body []byte) error {
	if err := d.Validate(); err != nil {
		return err
	}

	var operation *Operation
	for i := range d.Operations {
		if d.Operations[i].ID == operationID {
			operation = &d.Operations[i]
			break
		}
	}
	if operation == nil {
		return invalid("operation", fmt.Sprintf("no operation with id %q", operationID))
	}

	var response *Response
	for i := range operation.Responses {
		if operation.Responses[i].Status == status {
			response = &operation.Responses[i]
			break
		}
	}
	if response == nil {
		return invalid("status", fmt.Sprintf("operation %q declares no status %d", operationID, status))
	}

	var schema *Schema
	for i := range response.Content {
		if response.Content[i].Type == "application/json" {
			schema = &response.Content[i].Schema
			break
		}
	}
	if schema == nil {
		return invalid("response.content", "no application/json media type is declared")
	}

	var value any
	if err := json.Unmarshal(body, &value); err != nil {
		return invalid("body", "not valid JSON: "+err.Error())
	}
	return checkValue(d, *schema, value, "body", 0)
}

// checkValue walks one decoded JSON value against a schema. depth bounds
// reference recursion so a self-referential component cannot loop forever.
func checkValue(document Document, schema Schema, value any, field string, depth int) error {
	if depth > 64 {
		return invalid(field, "reference depth exceeds 64")
	}
	if value == nil && schema.Nullable {
		return nil
	}
	switch schema.Kind {
	case SchemaUnknown:
		return nil
	case SchemaReference:
		for _, component := range document.Components {
			if component.Name == schema.Ref {
				return checkValue(document, component.Schema, value, field, depth+1)
			}
		}
		return invalid(field, fmt.Sprintf("component %q is not declared", schema.Ref))
	case SchemaNull:
		if value != nil {
			return invalid(field, "want null")
		}
		return nil
	case SchemaObject:
		object, ok := value.(map[string]any)
		if !ok {
			return invalid(field, "want an object")
		}
		for _, name := range schema.Required {
			if _, present := object[name]; !present {
				return invalid(field+"."+name, fmt.Sprintf("missing required property %q", name))
			}
		}
		for _, property := range schema.Properties {
			member, present := object[property.Name]
			if !present {
				continue
			}
			if err := checkValue(document, property.Schema, member, field+"."+property.Name, depth+1); err != nil {
				return err
			}
		}
		return nil
	case SchemaArray:
		array, ok := value.([]any)
		if !ok {
			return invalid(field, "want an array")
		}
		for i, member := range array {
			if err := checkValue(document, *schema.Items, member, field+"["+strconv.Itoa(i)+"]", depth+1); err != nil {
				return err
			}
		}
		return nil
	case SchemaString:
		text, ok := value.(string)
		if !ok {
			return invalid(field, "want a string")
		}
		if len(schema.Enum) > 0 && !slices.Contains(schema.Enum, text) {
			return invalid(field, fmt.Sprintf("%q is not in the declared enum", text))
		}
		length := utf8.RuneCountInString(text)
		if schema.MinLength != nil && length < *schema.MinLength {
			return invalid(field, fmt.Sprintf("length %d is less than minLength %d", length, *schema.MinLength))
		}
		if schema.MaxLength != nil && length > *schema.MaxLength {
			return invalid(field, fmt.Sprintf("length %d is greater than maxLength %d", length, *schema.MaxLength))
		}
		if schema.Pattern != "" {
			compiled, err := regexp.Compile(schema.Pattern)
			if err != nil {
				return invalid(field, "declared pattern does not compile")
			}
			if !compiled.MatchString(text) {
				return invalid(field, "does not match the declared pattern")
			}
		}
		return nil
	case SchemaInteger:
		number, ok := value.(float64)
		if !ok || math.Trunc(number) != number {
			return invalid(field, "want an integer")
		}
		return checkNumberRange(field, schema, number)
	case SchemaNumber:
		number, ok := value.(float64)
		if !ok {
			return invalid(field, "want a number")
		}
		return checkNumberRange(field, schema, number)
	case SchemaBoolean:
		if _, ok := value.(bool); !ok {
			return invalid(field, "want a boolean")
		}
		return nil
	default:
		return invalid(field, "unknown schema kind")
	}
}

// checkNumberRange enforces minimum and maximum on a decoded JSON number.
func checkNumberRange(field string, schema Schema, number float64) error {
	if schema.Minimum != nil && number < *schema.Minimum {
		return invalid(field, fmt.Sprintf("value %v is less than minimum %v", number, *schema.Minimum))
	}
	if schema.Maximum != nil && number > *schema.Maximum {
		return invalid(field, fmt.Sprintf("value %v is greater than maximum %v", number, *schema.Maximum))
	}
	return nil
}
