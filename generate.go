package openapi

import (
	"fmt"
	"slices"
	"strings"
	"unicode"

	httpx "github.com/concertalis/http"
)

// permissionScheme is the security scheme name descriptor permissions are
// published under. Descriptors record permissions, not OAuth scopes, so the
// generated requirement lists each permission as a scope of one scheme.
const permissionScheme = "permissions"

// RegistryFromDescriptors projects http route descriptors onto the registry
// vocabulary this module owns.
//
// A descriptor names its DTOs but carries no shape for them. When a name has a
// matching Component it becomes a $ref; otherwise it is published as an
// explicit unknown schema, because inventing a shape would claim knowledge the
// descriptor does not have. The generated document is therefore complete for
// everything the descriptors state and honest about everything they omit.
func RegistryFromDescriptors(descriptors []httpx.RouteDescriptor, components []Component, info Info) (Registry, error) {
	declared := make(map[string]struct{}, len(components))
	for _, component := range components {
		declared[component.Name] = struct{}{}
	}

	registry := Registry{
		Info:       info,
		Components: make([]Component, len(components)),
	}
	copy(registry.Components, components)
	registry.Operations = make([]Operation, 0, len(descriptors))
	for i, descriptor := range descriptors {
		operation, err := operationFromDescriptor(descriptor, declared)
		if err != nil {
			return Registry{}, fmt.Errorf("descriptors[%d]: %w", i, err)
		}
		registry.Operations = append(registry.Operations, operation)
	}
	return registry, nil
}

// GenerateFromDescriptors projects route descriptors and generates the
// document in one call. It is the descriptor-facing form of Generate.
func GenerateFromDescriptors(descriptors []httpx.RouteDescriptor, components []Component, info Info) (Document, error) {
	registry, err := RegistryFromDescriptors(descriptors, components, info)
	if err != nil {
		return Document{}, err
	}
	return Generate(registry)
}

func operationFromDescriptor(descriptor httpx.RouteDescriptor, declared map[string]struct{}) (Operation, error) {
	method, err := ParseMethod(strings.ToUpper(descriptor.Method))
	if err != nil {
		return Operation{}, err
	}
	id := descriptor.Name
	if id == "" {
		id = derivedID(method, descriptor.Pattern)
	}
	summary := descriptor.Name
	if summary == "" {
		summary = strings.ToUpper(string(method)) + " " + descriptor.Pattern
	}

	requestTypes := requestContentTypes(descriptor.Request, method)
	request := make([]MediaType, 0, len(requestTypes))
	for _, contentType := range requestTypes {
		request = append(request, MediaType{
			Type:   contentType,
			Schema: dtoSchema(descriptor.Request.DTO, declared),
		})
	}

	statuses := descriptor.Response.Statuses
	if len(statuses) == 0 {
		statuses = []int{200}
	}
	responseTypes := descriptor.Response.ContentTypes
	if len(responseTypes) == 0 && descriptor.Response.DTO != "" {
		responseTypes = []string{"application/json"}
	}
	responses := make([]Response, 0, len(statuses))
	for _, status := range statuses {
		dto := descriptor.Response.DTO
		if status >= 400 && descriptor.Response.ErrorSchema != "" {
			dto = descriptor.Response.ErrorSchema
		}
		responses = append(responses, Response{
			Status:      status,
			Description: fmt.Sprintf("%d response", status),
			Content:     mediaFromTypes(responseTypes, dto, declared),
		})
	}

	operation := Operation{
		ID:         id,
		Method:     method,
		Path:       descriptor.Pattern,
		Summary:    summary,
		Parameters: pathParametersFromPattern(descriptor.Pattern),
		Request:    request,
		Responses:  responses,
	}
	if len(descriptor.Permissions) > 0 {
		operation.Security = []SecurityRequirement{{
			Scheme: permissionScheme,
			Scopes: descriptor.Permissions,
		}}
	}
	return operation, nil
}

// requestContentTypes decides whether a route publishes a request body and
// which media types it carries. Explicit content types and a body or multipart
// source publish a body; sources without either suppress it. With no sources
// at all, an empty struct input and GET or HEAD publish no body, while other
// inputs keep the historical JSON body because the descriptor has no better
// information.
func requestContentTypes(request httpx.RequestDescriptor, method Method) []string {
	if len(request.ContentTypes) > 0 {
		return slices.Clone(request.ContentTypes)
	}
	hasBody := slices.Contains(request.Sources, httpx.SourceBody)
	hasMultipart := slices.Contains(request.Sources, httpx.SourceMultipart)
	if len(request.Sources) > 0 {
		switch {
		case hasMultipart:
			return []string{"multipart/form-data"}
		case hasBody:
			return []string{"application/json"}
		default:
			return nil
		}
	}
	if request.DTO == "" || request.DTO == "struct {}" || method == MethodGet || method == MethodHead {
		return nil
	}
	return []string{"application/json"}
}

func mediaFromTypes(types []string, dto string, declared map[string]struct{}) []MediaType {
	media := make([]MediaType, 0, len(types))
	for _, contentType := range types {
		media = append(media, MediaType{Type: contentType, Schema: dtoSchema(dto, declared)})
	}
	return media
}

// dtoSchema references a declared component and marks an undeclared DTO as
// unknown rather than emitting a dangling reference.
func dtoSchema(name string, declared map[string]struct{}) Schema {
	if name == "" {
		return Schema{Kind: SchemaUnknown}
	}
	if _, ok := declared[name]; ok {
		return Schema{Kind: SchemaReference, Ref: name}
	}
	return Schema{Kind: SchemaUnknown}
}

// pathParametersFromPattern declares every {name} in the pattern as a required
// string path parameter.
func pathParametersFromPattern(pattern string) []Parameter {
	names, err := pathParameters(pattern)
	if err != nil {
		// The operation validator reports the malformed pattern with a precise
		// field, so a partial list here is the honest result.
		return nil
	}
	parameters := make([]Parameter, 0, len(names))
	for _, name := range names {
		parameters = append(parameters, Parameter{
			Name:     name,
			In:       LocationPath,
			Required: true,
			Schema:   Schema{Kind: SchemaString},
		})
	}
	return parameters
}

// derivedID builds a stable operation identifier from a method and pattern when
// the descriptor carries no name, for example "get.users.id" for GET
// /users/{id}.
func derivedID(method Method, pattern string) string {
	var builder strings.Builder
	builder.WriteString(strings.ToLower(method.String()))
	lastDot := false
	for _, r := range pattern {
		switch {
		case unicode.IsLetter(r), unicode.IsDigit(r):
			builder.WriteRune(unicode.ToLower(r))
			lastDot = false
		case !lastDot:
			builder.WriteByte('.')
			lastDot = true
		}
	}
	id := strings.Trim(builder.String(), ".")
	if id == "" {
		return "operation"
	}
	if len(id) > 128 {
		id = id[:128]
	}
	return id
}
