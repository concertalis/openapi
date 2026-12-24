package openapi

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/concertalis/validator"
)

// applyRequestRules folds validator metadata into a request component schema.
// Rules are checked against the generated fields first, then any rule a schema
// cannot express, or that does not run in the default group, is left out.
func applyRequestRules(root *Schema, rules []validator.Metadata) error {
	for i, meta := range rules {
		if err := meta.Validate(); err != nil {
			return invalid(fmt.Sprintf("rules[%d]", i), err.Error())
		}
		var target *Schema
		var parent *Schema
		var propertyName string
		expressible := true
		for _, path := range meta.Paths {
			resolved, resolvedParent, name, pathExpressible, found := resolveRulePath(root, path)
			if !found {
				return invalid(fmt.Sprintf("rules[%d].path", i), fmt.Sprintf("field %q does not exist", path.String()))
			}
			if len(meta.Paths) == 1 {
				target, parent, propertyName = resolved, resolvedParent, name
				expressible = pathExpressible
			} else if !pathExpressible {
				expressible = false
			}
		}
		if !slices.Contains(meta.Groups, validator.DefaultGroup) || meta.RuntimeOnly() || !expressible || target == nil {
			continue
		}
		switch meta.Rule {
		case "required":
			if parent != nil {
				if !slices.Contains(parent.Required, propertyName) {
					parent.Required = append(parent.Required, propertyName)
				}
				target.Nullable = false
			}
		case "length":
			applyLength(target, meta.Params)
		case "range":
			applyRange(target, meta.Params)
		case "pattern":
			expr, ok := meta.Params.Get("pattern")
			if !ok || !safePattern(expr.Value) || target.Pattern != "" {
				continue
			}
			target.Pattern = expr.Value
		case "enum":
			applyEnum(target, meta.Params)
		}
	}
	return nil
}

// resolveRulePath walks a dotted field path over the generated object schemas.
// It returns pointers so the caller can update a property or its parent.
func resolveRulePath(root *Schema, path validator.FieldPath) (target, parent *Schema, propertyName string, expressible, found bool) {
	if path.IsRoot() {
		return root, nil, "", true, true
	}
	expressible = true
	current := root
	segments := strings.Split(string(path), ".")
	for i, segment := range segments {
		base, _, indexed := strings.Cut(segment, "[")
		if current.Kind != SchemaObject {
			return nil, nil, "", false, false
		}
		index := -1
		for j := range current.Properties {
			if current.Properties[j].Name == base {
				index = j
				break
			}
		}
		if index < 0 {
			return nil, nil, "", false, false
		}
		property := &current.Properties[index]
		if indexed {
			expressible = false
			if i == len(segments)-1 {
				return &property.Schema, current, property.Name, false, true
			}
			if property.Schema.Kind != SchemaArray || property.Schema.Items == nil {
				return nil, nil, "", false, false
			}
			current = property.Schema.Items
			continue
		}
		if i == len(segments)-1 {
			return &property.Schema, current, property.Name, expressible, true
		}
		current = &property.Schema
	}
	return nil, nil, "", false, false
}

func applyLength(target *Schema, params validator.Params) {
	if target.Kind != SchemaString {
		return
	}
	minParam, okMin := params.Get("min")
	maxParam, okMax := params.Get("max")
	if !okMin || !okMax {
		return
	}
	minimum, errMin := strconv.Atoi(minParam.Value)
	maximum, errMax := strconv.Atoi(maxParam.Value)
	if errMin != nil || errMax != nil {
		return
	}
	if target.MinLength == nil || minimum > *target.MinLength {
		value := minimum
		target.MinLength = &value
	}
	if target.MaxLength == nil || maximum < *target.MaxLength {
		value := maximum
		target.MaxLength = &value
	}
}

func applyRange(target *Schema, params validator.Params) {
	if target.Kind != SchemaInteger && target.Kind != SchemaNumber {
		return
	}
	minParam, okMin := params.Get("min")
	maxParam, okMax := params.Get("max")
	if !okMin || !okMax {
		return
	}
	minimum, errMin := strconv.ParseFloat(minParam.Value, 64)
	maximum, errMax := strconv.ParseFloat(maxParam.Value, 64)
	if errMin != nil || errMax != nil {
		return
	}
	if target.Minimum == nil || minimum > *target.Minimum {
		value := minimum
		target.Minimum = &value
	}
	if target.Maximum == nil || maximum < *target.Maximum {
		value := maximum
		target.Maximum = &value
	}
}

func applyEnum(target *Schema, params validator.Params) {
	if target.Kind != SchemaString || len(target.Enum) > 0 {
		return
	}
	var values []string
	for _, param := range params {
		if param.Name != "value" || slices.Contains(values, param.Value) {
			continue
		}
		values = append(values, param.Value)
	}
	if len(values) > 0 {
		target.Enum = values
	}
}
