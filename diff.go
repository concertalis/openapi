package openapi

import (
	"fmt"
	"slices"
	"strings"
)

// parameterKey identifies one parameter within an operation.
type parameterKey struct {
	name string
	in   Location
}

// Diff compares two valid documents and returns the classified differences.
// Operations are matched by (Method, Path). A named component is compared with
// the request rules, because one component can be shared by a request and a
// response and the stricter verdict is the safe one.
func Diff(old, next Document) (Report, error) {
	if err := old.Validate(); err != nil {
		return Report{}, fmt.Errorf("old document: %w", err)
	}
	if err := next.Validate(); err != nil {
		return Report{}, fmt.Errorf("next document: %w", err)
	}

	var changes []Change
	oldOperations := make(map[operationKey]Operation, len(old.Operations))
	for _, operation := range old.Operations {
		oldOperations[operationKey{method: operation.Method, path: operation.Path}] = operation
	}
	nextOperations := make(map[operationKey]Operation, len(next.Operations))
	for _, operation := range next.Operations {
		nextOperations[operationKey{method: operation.Method, path: operation.Path}] = operation
	}

	for _, operation := range old.Operations {
		if _, ok := nextOperations[operationKey{method: operation.Method, path: operation.Path}]; !ok {
			changes = append(changes, Change{
				Path:          operationPath(operation),
				Kind:          ChangeRemoved,
				Compatibility: Breaking,
				Message:       "operation removed",
			})
		}
	}
	for _, operation := range next.Operations {
		oldOperation, ok := oldOperations[operationKey{method: operation.Method, path: operation.Path}]
		if !ok {
			changes = append(changes, Change{
				Path:          operationPath(operation),
				Kind:          ChangeAdded,
				Compatibility: Compatible,
				Message:       "operation added",
			})
			continue
		}
		changes = append(changes, diffOperation(oldOperation, operation)...)
	}

	changes = append(changes, diffComponents(old.Components, next.Components)...)
	return Report{Changes: changes}, nil
}

func operationPath(operation Operation) string {
	return "paths." + operation.Path + "." + strings.ToLower(operation.Method.String())
}

func diffOperation(old, next Operation) []Change {
	base := operationPath(next)
	var changes []Change

	if old.ID != next.ID {
		changes = append(changes, Change{
			Path:          base + ".operationId",
			Kind:          ChangeModified,
			Compatibility: Breaking,
			Message:       fmt.Sprintf("%q renamed to %q", old.ID, next.ID),
		})
	}
	if !old.Deprecated && next.Deprecated {
		changes = append(changes, Change{
			Path:          base + ".deprecated",
			Kind:          ChangeModified,
			Compatibility: Compatible,
			Message:       "operation deprecated",
		})
	}

	changes = append(changes, diffParameters(base, old.Parameters, next.Parameters)...)
	changes = append(changes, diffMediaTypes(base+".requestBody", old.Request, next.Request, true)...)
	changes = append(changes, diffResponses(base, old.Responses, next.Responses)...)
	changes = append(changes, diffSecurity(base, old.Security, next.Security)...)
	return changes
}

func diffParameters(base string, old, next []Parameter) []Change {
	var changes []Change
	oldParameters := make(map[parameterKey]Parameter, len(old))
	for _, parameter := range old {
		oldParameters[parameterKey{name: parameter.Name, in: parameter.In}] = parameter
	}
	nextParameters := make(map[parameterKey]Parameter, len(next))
	for _, parameter := range next {
		nextParameters[parameterKey{name: parameter.Name, in: parameter.In}] = parameter
	}

	for _, parameter := range old {
		key := parameterKey{name: parameter.Name, in: parameter.In}
		if _, ok := nextParameters[key]; !ok {
			changes = append(changes, Change{
				Path:          parameterPath(base, parameter),
				Kind:          ChangeRemoved,
				Compatibility: Breaking,
				Message:       "parameter removed",
			})
		}
	}
	for _, parameter := range next {
		key := parameterKey{name: parameter.Name, in: parameter.In}
		path := parameterPath(base, parameter)
		oldParameter, ok := oldParameters[key]
		if !ok {
			compatibility := Compatible
			if parameter.Required {
				compatibility = Breaking
			}
			changes = append(changes, Change{
				Path:          path,
				Kind:          ChangeAdded,
				Compatibility: compatibility,
				Message:       "parameter added",
			})
			continue
		}
		if !oldParameter.Required && parameter.Required {
			changes = append(changes, Change{
				Path:          path + ".required",
				Kind:          ChangeModified,
				Compatibility: Breaking,
				Message:       "parameter became required",
			})
		}
		if oldParameter.Required && !parameter.Required {
			changes = append(changes, Change{
				Path:          path + ".required",
				Kind:          ChangeModified,
				Compatibility: Compatible,
				Message:       "parameter became optional",
			})
		}
		changes = append(changes, diffSchema(path+".schema", oldParameter.Schema, parameter.Schema, true)...)
	}
	return changes
}

func parameterPath(base string, parameter Parameter) string {
	return base + ".parameters." + parameter.In.String() + "." + parameter.Name
}

func diffMediaTypes(base string, old, next []MediaType, request bool) []Change {
	var changes []Change
	oldTypes := make(map[string]Schema, len(old))
	for _, media := range old {
		oldTypes[media.Type] = media.Schema
	}
	nextTypes := make(map[string]Schema, len(next))
	for _, media := range next {
		nextTypes[media.Type] = media.Schema
	}

	for _, media := range old {
		if _, ok := nextTypes[media.Type]; !ok {
			changes = append(changes, Change{
				Path:          base + "." + media.Type,
				Kind:          ChangeRemoved,
				Compatibility: Breaking,
				Message:       "media type removed",
			})
		}
	}
	for _, media := range next {
		path := base + "." + media.Type
		oldSchema, ok := oldTypes[media.Type]
		if !ok {
			changes = append(changes, Change{
				Path:          path,
				Kind:          ChangeAdded,
				Compatibility: Compatible,
				Message:       "media type added",
			})
			continue
		}
		changes = append(changes, diffSchema(path+".schema", oldSchema, media.Schema, request)...)
	}
	return changes
}

func diffResponses(base string, old, next []Response) []Change {
	var changes []Change
	oldResponses := make(map[int]Response, len(old))
	for _, response := range old {
		oldResponses[response.Status] = response
	}
	nextResponses := make(map[int]Response, len(next))
	for _, response := range next {
		nextResponses[response.Status] = response
	}

	for _, response := range old {
		if _, ok := nextResponses[response.Status]; !ok {
			changes = append(changes, Change{
				Path:          base + ".responses." + itoa(response.Status),
				Kind:          ChangeRemoved,
				Compatibility: Breaking,
				Message:       "response removed",
			})
		}
	}
	for _, response := range next {
		path := base + ".responses." + itoa(response.Status)
		oldResponse, ok := oldResponses[response.Status]
		if !ok {
			changes = append(changes, Change{
				Path:          path,
				Kind:          ChangeAdded,
				Compatibility: Compatible,
				Message:       "response added",
			})
			continue
		}
		if oldResponse.Description != response.Description {
			changes = append(changes, Change{
				Path:          path + ".description",
				Kind:          ChangeModified,
				Compatibility: Compatible,
				Message:       "description changed",
			})
		}
		changes = append(changes, diffMediaTypes(path+".content", oldResponse.Content, response.Content, false)...)
	}
	return changes
}

func diffSecurity(base string, old, next []SecurityRequirement) []Change {
	var changes []Change
	oldSchemes := make(map[string][]string, len(old))
	for _, requirement := range old {
		oldSchemes[requirement.Scheme] = requirement.Scopes
	}
	nextSchemes := make(map[string][]string, len(next))
	for _, requirement := range next {
		nextSchemes[requirement.Scheme] = requirement.Scopes
	}

	for _, requirement := range old {
		if _, ok := nextSchemes[requirement.Scheme]; !ok {
			changes = append(changes, Change{
				Path:          base + ".security." + requirement.Scheme,
				Kind:          ChangeRemoved,
				Compatibility: Compatible,
				Message:       "security requirement removed",
			})
		}
	}
	for _, requirement := range next {
		path := base + ".security." + requirement.Scheme
		oldScopes, ok := oldSchemes[requirement.Scheme]
		if !ok {
			changes = append(changes, Change{
				Path:          path,
				Kind:          ChangeAdded,
				Compatibility: Breaking,
				Message:       "security requirement added",
			})
			continue
		}
		for _, scope := range requirement.Scopes {
			if !slices.Contains(oldScopes, scope) {
				changes = append(changes, Change{
					Path:          path + ".scopes." + scope,
					Kind:          ChangeAdded,
					Compatibility: Breaking,
					Message:       "required scope added",
				})
			}
		}
		for _, scope := range oldScopes {
			if !slices.Contains(requirement.Scopes, scope) {
				changes = append(changes, Change{
					Path:          path + ".scopes." + scope,
					Kind:          ChangeRemoved,
					Compatibility: Compatible,
					Message:       "required scope removed",
				})
			}
		}
	}
	return changes
}

func diffComponents(old, next []Component) []Change {
	var changes []Change
	oldComponents := make(map[string]Schema, len(old))
	for _, component := range old {
		oldComponents[component.Name] = component.Schema
	}
	nextComponents := make(map[string]Schema, len(next))
	for _, component := range next {
		nextComponents[component.Name] = component.Schema
	}

	for _, component := range old {
		if _, ok := nextComponents[component.Name]; !ok {
			changes = append(changes, Change{
				Path:          "components." + component.Name,
				Kind:          ChangeRemoved,
				Compatibility: Breaking,
				Message:       "component removed",
			})
		}
	}
	for _, component := range next {
		path := "components." + component.Name
		oldSchema, ok := oldComponents[component.Name]
		if !ok {
			changes = append(changes, Change{
				Path:          path,
				Kind:          ChangeAdded,
				Compatibility: Compatible,
				Message:       "component added",
			})
			continue
		}
		changes = append(changes, diffSchema(path, oldSchema, component.Schema, true)...)
	}
	return changes
}

// diffSchema compares two schemas. request selects the stricter request rules
// for a property that exists only in the next schema: a new required request
// property is breaking, a new response property is compatible.
func diffSchema(base string, old, next Schema, request bool) []Change {
	var changes []Change

	if old.Kind != next.Kind {
		return []Change{{
			Path:          base + ".kind",
			Kind:          ChangeModified,
			Compatibility: Breaking,
			Message:       fmt.Sprintf("%s changed to %s", old.Kind, next.Kind),
		}}
	}
	if old.Ref != next.Ref {
		changes = append(changes, Change{
			Path:          base + ".ref",
			Kind:          ChangeModified,
			Compatibility: Breaking,
			Message:       fmt.Sprintf("%q changed to %q", old.Ref, next.Ref),
		})
	}
	if old.Format != next.Format {
		changes = append(changes, Change{
			Path:          base + ".format",
			Kind:          ChangeModified,
			Compatibility: Breaking,
			Message:       fmt.Sprintf("%q changed to %q", old.Format, next.Format),
		})
	}
	changes = append(changes, diffLowerBound(base+".minLength", old.MinLength, next.MinLength, request)...)
	changes = append(changes, diffUpperBound(base+".maxLength", old.MaxLength, next.MaxLength, request)...)
	changes = append(changes, diffPattern(base+".pattern", old.Pattern, next.Pattern, request)...)
	changes = append(changes, diffLowerBound(base+".minimum", old.Minimum, next.Minimum, request)...)
	changes = append(changes, diffUpperBound(base+".maximum", old.Maximum, next.Maximum, request)...)
	if old.Nullable && !next.Nullable {
		changes = append(changes, Change{
			Path:          base + ".nullable",
			Kind:          ChangeModified,
			Compatibility: Breaking,
			Message:       "null is no longer accepted",
		})
	}
	if !old.Nullable && next.Nullable {
		changes = append(changes, Change{
			Path:          base + ".nullable",
			Kind:          ChangeModified,
			Compatibility: Compatible,
			Message:       "null is now accepted",
		})
	}
	if !sameStringSet(old.Enum, next.Enum) {
		changes = append(changes, Change{
			Path:          base + ".enum",
			Kind:          ChangeModified,
			Compatibility: Breaking,
			Message:       "enum values changed",
		})
	}

	if old.Kind == SchemaObject && next.Kind == SchemaObject {
		changes = append(changes, diffProperties(base, old, next, request)...)
		changes = append(changes, diffRequired(base, old, next, request)...)
	}
	if old.Kind == SchemaArray && next.Kind == SchemaArray && old.Items != nil && next.Items != nil {
		changes = append(changes, diffSchema(base+".items", *old.Items, *next.Items, request)...)
	}
	return changes
}

// diffLowerBound compares a lower bound such as minLength or minimum. Raising
// or adding a lower bound is stricter; lowering or removing it is looser.
func diffLowerBound[T int | float64](path string, old, next *T, request bool) []Change {
	oldValue, hasOld := derefBound(old)
	nextValue, hasNext := derefBound(next)
	if hasOld == hasNext && (!hasOld || oldValue == nextValue) {
		return nil
	}
	stricter := hasNext && (!hasOld || nextValue > oldValue)
	kind := ChangeModified
	switch {
	case !hasOld && hasNext:
		kind = ChangeAdded
	case hasOld && !hasNext:
		kind = ChangeRemoved
	}
	return []Change{{
		Path:          path,
		Kind:          kind,
		Compatibility: boundCompatibility(stricter, request),
		Message:       boundMessage(stricter, kind),
	}}
}

// diffUpperBound compares an upper bound such as maxLength or maximum.
// Lowering or adding an upper bound is stricter; raising or removing it is
// looser.
func diffUpperBound[T int | float64](path string, old, next *T, request bool) []Change {
	oldValue, hasOld := derefBound(old)
	nextValue, hasNext := derefBound(next)
	if hasOld == hasNext && (!hasOld || oldValue == nextValue) {
		return nil
	}
	stricter := hasNext && (!hasOld || nextValue < oldValue)
	kind := ChangeModified
	switch {
	case !hasOld && hasNext:
		kind = ChangeAdded
	case hasOld && !hasNext:
		kind = ChangeRemoved
	}
	return []Change{{
		Path:          path,
		Kind:          kind,
		Compatibility: boundCompatibility(stricter, request),
		Message:       boundMessage(stricter, kind),
	}}
}

func derefBound[T int | float64](value *T) (T, bool) {
	if value == nil {
		var zero T
		return zero, false
	}
	return *value, true
}

// boundCompatibility makes a stricter rule breaking in a request and a looser
// rule breaking in a response.
func boundCompatibility(stricter, request bool) Compatibility {
	if request {
		if stricter {
			return Breaking
		}
		return Compatible
	}
	if stricter {
		return Compatible
	}
	return Breaking
}

func boundMessage(stricter bool, kind ChangeKind) string {
	if kind == ChangeAdded {
		return "constraint added"
	}
	if kind == ChangeRemoved {
		return "constraint removed"
	}
	if stricter {
		return "constraint tightened"
	}
	return "constraint loosened"
}

// diffPattern treats an added pattern as stricter and a removed one as looser.
// Two different patterns cannot be ordered, so a change is breaking in both
// directions, as an enum change is.
func diffPattern(path, old, next string, request bool) []Change {
	if old == next {
		return nil
	}
	kind := ChangeModified
	compatibility := Breaking
	switch {
	case old == "" && next != "":
		kind = ChangeAdded
		if request {
			compatibility = Breaking
		} else {
			compatibility = Compatible
		}
	case old != "" && next == "":
		kind = ChangeRemoved
		if request {
			compatibility = Compatible
		} else {
			compatibility = Breaking
		}
	}
	return []Change{{
		Path:          path,
		Kind:          kind,
		Compatibility: compatibility,
		Message:       "pattern changed",
	}}
}

func diffProperties(base string, old, next Schema, request bool) []Change {
	var changes []Change
	oldProperties := make(map[string]Schema, len(old.Properties))
	for _, property := range old.Properties {
		oldProperties[property.Name] = property.Schema
	}
	nextProperties := make(map[string]Schema, len(next.Properties))
	for _, property := range next.Properties {
		nextProperties[property.Name] = property.Schema
	}

	for _, property := range old.Properties {
		if _, ok := nextProperties[property.Name]; !ok {
			changes = append(changes, Change{
				Path:          base + ".properties." + property.Name,
				Kind:          ChangeRemoved,
				Compatibility: Breaking,
				Message:       "property removed",
			})
		}
	}
	for _, property := range next.Properties {
		path := base + ".properties." + property.Name
		oldSchema, ok := oldProperties[property.Name]
		if !ok {
			compatibility := Compatible
			if request && slices.Contains(next.Required, property.Name) {
				compatibility = Breaking
			}
			changes = append(changes, Change{
				Path:          path,
				Kind:          ChangeAdded,
				Compatibility: compatibility,
				Message:       "property added",
			})
			continue
		}
		changes = append(changes, diffSchema(path, oldSchema, property.Schema, request)...)
	}
	return changes
}

// diffRequired compares the required list of properties that already existed,
// so a newly added property is reported once by diffProperties.
func diffRequired(base string, old, next Schema, request bool) []Change {
	if !request {
		return nil
	}
	var changes []Change
	oldProperties := make(map[string]struct{}, len(old.Properties))
	for _, property := range old.Properties {
		oldProperties[property.Name] = struct{}{}
	}
	nextProperties := make(map[string]struct{}, len(next.Properties))
	for _, property := range next.Properties {
		nextProperties[property.Name] = struct{}{}
	}

	for _, name := range next.Required {
		if _, existed := oldProperties[name]; !existed {
			continue
		}
		if !slices.Contains(old.Required, name) {
			changes = append(changes, Change{
				Path:          base + ".required." + name,
				Kind:          ChangeAdded,
				Compatibility: Breaking,
				Message:       "property became required",
			})
		}
	}
	for _, name := range old.Required {
		if _, stillPresent := nextProperties[name]; !stillPresent {
			continue
		}
		if !slices.Contains(next.Required, name) {
			changes = append(changes, Change{
				Path:          base + ".required." + name,
				Kind:          ChangeRemoved,
				Compatibility: Compatible,
				Message:       "property became optional",
			})
		}
	}
	return changes
}

func sameStringSet(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	seen := make(map[string]struct{}, len(a))
	for _, value := range a {
		seen[value] = struct{}{}
	}
	for _, value := range b {
		if _, ok := seen[value]; !ok {
			return false
		}
	}
	return true
}
