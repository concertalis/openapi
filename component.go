package openapi

import (
	"cmp"
	"encoding"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"time"
	"unicode"

	httpx "github.com/concertalis/http"
	"github.com/concertalis/validator"
)

var (
	timeType           = reflect.TypeFor[time.Time]()
	numberType         = reflect.TypeFor[json.Number]()
	jsonMarshalerType  = reflect.TypeFor[json.Marshaler]()
	textMarshalerType  = reflect.TypeFor[encoding.TextMarshaler]()
	uploadType         = reflect.TypeFor[httpx.Upload]()
	uploadSliceType    = reflect.SliceOf(uploadType)
	timeStringSchema   = Schema{Kind: SchemaString, Format: "date-time"}
	unknownSchemaValue = Schema{Kind: SchemaUnknown}
)

// RequestComponent builds the component for a request DTO from its Go type and
// the metadata of the validator rules that guard it. The component name is the
// Go type name, which is the DTO name a route descriptor records. Validator
// rules that a JSON Schema cannot express, or that belong only to a non-default
// group, are left out; a rule naming a field that does not exist is an error.
func RequestComponent[T any](rules ...validator.Metadata) (Component, error) {
	return buildComponent[T](rules, true)
}

// ResponseComponent builds the component for a response DTO from its Go type.
// A field is required unless it is tagged omitempty or omitzero.
func ResponseComponent[T any]() (Component, error) {
	return buildComponent[T](nil, false)
}

func buildComponent[T any](rules []validator.Metadata, request bool) (Component, error) {
	name := reflect.TypeFor[T]().String()
	if !validComponentName(name) {
		return Component{}, invalid("component.name", fmt.Sprintf("%q is not a valid component name", name))
	}
	builder := schemaBuilder{request: request, active: make(map[reflect.Type]bool)}
	schema, err := builder.schemaFor(reflect.TypeFor[T]())
	if err != nil {
		return Component{}, err
	}
	if request {
		if err := applyRequestRules(&schema, rules); err != nil {
			return Component{}, err
		}
	}
	component := Component{Name: name, Schema: schema}
	if err := component.Validate(); err != nil {
		return Component{}, err
	}
	return component, nil
}

// schemaBuilder turns a Go type into a Schema while following encoding/json.
type schemaBuilder struct {
	active  map[reflect.Type]bool
	request bool
}

func (b *schemaBuilder) schemaFor(t reflect.Type) (Schema, error) {
	if t == nil {
		return unknownSchemaValue, nil
	}
	if t.Kind() == reflect.Pointer {
		if t.Elem() == timeType {
			schema := timeStringSchema
			schema.Nullable = true
			return schema, nil
		}
		if t.Implements(jsonMarshalerType) {
			return unknownSchemaValue, nil
		}
		if t.Implements(textMarshalerType) {
			return Schema{Kind: SchemaString, Nullable: true}, nil
		}
		schema, err := b.schemaFor(t.Elem())
		if err != nil {
			return Schema{}, err
		}
		return nullable(schema), nil
	}
	if t == timeType {
		return timeStringSchema, nil
	}
	if t.Implements(jsonMarshalerType) {
		return unknownSchemaValue, nil
	}
	if t.Implements(textMarshalerType) {
		return Schema{Kind: SchemaString}, nil
	}
	if t == numberType {
		return Schema{Kind: SchemaNumber}, nil
	}

	switch t.Kind() {
	case reflect.Bool:
		return Schema{Kind: SchemaBoolean}, nil
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		return Schema{Kind: SchemaInteger}, nil
	case reflect.Float32, reflect.Float64:
		return Schema{Kind: SchemaNumber}, nil
	case reflect.String:
		return Schema{Kind: SchemaString}, nil
	case reflect.Interface:
		return unknownSchemaValue, nil
	case reflect.Map, reflect.Func, reflect.Chan, reflect.Complex64, reflect.Complex128, reflect.UnsafePointer:
		return unknownSchemaValue, nil
	case reflect.Struct:
		return b.structSchema(t)
	case reflect.Slice:
		if b.active[t] {
			return unknownSchemaValue, nil
		}
		b.active[t] = true
		defer delete(b.active, t)
		elem := t.Elem()
		if elem.Kind() == reflect.Uint8 && !reflect.PointerTo(elem).Implements(jsonMarshalerType) &&
			!reflect.PointerTo(elem).Implements(textMarshalerType) {
			return Schema{Kind: SchemaString, Format: "byte", Nullable: true}, nil
		}
		items, err := b.schemaFor(elem)
		if err != nil {
			return Schema{}, err
		}
		return Schema{Kind: SchemaArray, Items: &items, Nullable: true}, nil
	case reflect.Array:
		if b.active[t] {
			return unknownSchemaValue, nil
		}
		b.active[t] = true
		defer delete(b.active, t)
		items, err := b.schemaFor(t.Elem())
		if err != nil {
			return Schema{}, err
		}
		return Schema{Kind: SchemaArray, Items: &items}, nil
	default:
		return unknownSchemaValue, nil
	}
}

// nullable marks a schema as accepting null. Reference and unknown schemas
// carry no nullable claim of their own.
func nullable(schema Schema) Schema {
	switch schema.Kind {
	case SchemaReference, SchemaUnknown:
		return schema
	default:
		schema.Nullable = true
		return schema
	}
}

func (b *schemaBuilder) structSchema(t reflect.Type) (Schema, error) {
	if b.active[t] {
		return unknownSchemaValue, nil
	}
	b.active[t] = true
	defer delete(b.active, t)

	fields := selectJSONFields(t, b.request)
	properties := make([]Property, 0, len(fields))
	var required []string
	for _, field := range fields {
		schema, err := b.fieldSchema(field)
		if err != nil {
			return Schema{}, err
		}
		properties = append(properties, Property{Name: field.name, Schema: schema})
		if !b.request && !field.omitEmpty && !field.omitZero && !field.throughPointer {
			required = append(required, field.name)
		}
	}
	return Schema{Kind: SchemaObject, Properties: properties, Required: required}, nil
}

func (b *schemaBuilder) fieldSchema(field jsonField) (Schema, error) {
	if field.quoted {
		schema := Schema{Kind: SchemaString}
		if field.typ.Kind() == reflect.Pointer {
			schema.Nullable = true
		}
		return schema, nil
	}
	return b.schemaFor(field.typ)
}

// jsonField is one field encoding/json would emit for a struct type.
type jsonField struct {
	name           string
	typ            reflect.Type
	index          []int
	tag            bool
	omitEmpty      bool
	omitZero       bool
	quoted         bool
	throughPointer bool
}

type fieldNode struct {
	typ            reflect.Type
	index          []int
	throughPointer bool
}

// selectJSONFields mirrors encoding/json's field discovery for a struct type,
// including tag names, ignored and unexported fields, embedded structs, field
// dominance and the string option. In request mode it also drops fields bound
// from the path, query, headers or uploads, which are not part of the body.
func selectJSONFields(t reflect.Type, request bool) []jsonField {
	var current []fieldNode
	next := []fieldNode{{typ: t}}
	var count, nextCount map[reflect.Type]int
	visited := make(map[reflect.Type]bool)
	var fields []jsonField

	for len(next) > 0 {
		current, next = next, current[:0]
		count, nextCount = nextCount, make(map[reflect.Type]int)
		for _, node := range current {
			if visited[node.typ] {
				continue
			}
			visited[node.typ] = true
			for i := range node.typ.NumField() {
				sf := node.typ.Field(i)
				if sf.Anonymous {
					embedded := sf.Type
					if embedded.Kind() == reflect.Pointer {
						embedded = embedded.Elem()
					}
					if !sf.IsExported() && embedded.Kind() != reflect.Struct {
						continue
					}
				} else if !sf.IsExported() {
					continue
				}
				if request && isRequestSourceField(sf) {
					continue
				}
				tag := sf.Tag.Get("json")
				if tag == "-" {
					continue
				}
				name, options := parseJSONTag(tag)
				if !validJSONTagName(name) {
					name = ""
				}
				index := make([]int, len(node.index)+1)
				copy(index, node.index)
				index[len(node.index)] = i

				fieldType := sf.Type
				if fieldType.Name() == "" && fieldType.Kind() == reflect.Pointer {
					fieldType = fieldType.Elem()
				}
				quoted := false
				if options.contains("string") {
					switch fieldType.Kind() {
					case reflect.Bool,
						reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
						reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr,
						reflect.Float32, reflect.Float64,
						reflect.String:
						quoted = true
					}
				}

				if name != "" || !sf.Anonymous || fieldType.Kind() != reflect.Struct {
					tagged := name != ""
					if name == "" {
						name = sf.Name
					}
					field := jsonField{
						name:           name,
						tag:            tagged,
						index:          index,
						typ:            sf.Type,
						omitEmpty:      options.contains("omitempty"),
						omitZero:       options.contains("omitzero"),
						quoted:         quoted,
						throughPointer: node.throughPointer,
					}
					fields = append(fields, field)
					if count[node.typ] > 1 {
						fields = append(fields, fields[len(fields)-1])
					}
					continue
				}

				nextCount[fieldType]++
				if nextCount[fieldType] == 1 {
					next = append(next, fieldNode{
						typ:            fieldType,
						index:          index,
						throughPointer: node.throughPointer || sf.Type.Kind() == reflect.Pointer,
					})
				}
			}
		}
	}

	slices.SortFunc(fields, func(a, b jsonField) int {
		if c := strings.Compare(a.name, b.name); c != 0 {
			return c
		}
		if c := cmp.Compare(len(a.index), len(b.index)); c != 0 {
			return c
		}
		if a.tag != b.tag {
			if a.tag {
				return -1
			}
			return 1
		}
		return slices.Compare(a.index, b.index)
	})

	out := fields[:0]
	for i := 0; i < len(fields); {
		name := fields[i].name
		advance := 1
		for i+advance < len(fields) && fields[i+advance].name == name {
			advance++
		}
		if advance > 1 {
			candidates := fields[i : i+advance]
			if len(candidates[0].index) != len(candidates[1].index) || candidates[0].tag != candidates[1].tag {
				out = append(out, candidates[0])
			}
		} else {
			out = append(out, fields[i])
		}
		i += advance
	}
	fields = out
	slices.SortFunc(fields, func(a, b jsonField) int {
		return slices.Compare(a.index, b.index)
	})
	return fields
}

func isRequestSourceField(field reflect.StructField) bool {
	if field.Tag.Get("path") != "" || field.Tag.Get("query") != "" || field.Tag.Get("header") != "" {
		return true
	}
	return field.Type == uploadType || field.Type == uploadSliceType
}

type tagOptions string

func parseJSONTag(tag string) (string, tagOptions) {
	name, options, _ := strings.Cut(tag, ",")
	return name, tagOptions(options)
}

func (o tagOptions) contains(name string) bool {
	for options := string(o); options != ""; {
		var current string
		current, options, _ = strings.Cut(options, ",")
		if current == name {
			return true
		}
	}
	return false
}

// validJSONTagName follows encoding/json's tag-name rule.
func validJSONTagName(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		switch {
		case strings.ContainsRune("!#$%&()*+-./:;<=>?@[]^_{|}~ ", r):
		case !unicode.IsLetter(r) && !unicode.IsDigit(r):
			return false
		}
	}
	return true
}
