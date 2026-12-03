package openapi

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

func baseOperation() Operation {
	return Operation{
		ID:      "items.create",
		Method:  MethodPost,
		Path:    "/items",
		Summary: "Create an item",
		Request: []MediaType{{Type: "application/json", Schema: ref("Payload")}},
		Responses: []Response{{
			Status:      200,
			Description: "ok",
			Content:     []MediaType{{Type: "application/json", Schema: ref("Payload")}},
		}},
	}
}

func basePayload() Component {
	return Component{
		Name: "Payload",
		Schema: Schema{
			Kind:       SchemaObject,
			Properties: []Property{{Name: "name", Schema: Schema{Kind: SchemaString}}},
			Required:   []string{"name"},
		},
	}
}

func baseComponents() []Component { return []Component{basePayload()} }

func registryOf(operation Operation, components []Component) Registry {
	return registryWithOperations(components, operation)
}

func registryWithOperations(components []Component, operations ...Operation) Registry {
	return Registry{
		Info:       Info{Title: "Test", Version: testVersion()},
		Operations: operations,
		Components: components,
	}
}

func documentOf(t *testing.T, registry Registry) Document {
	t.Helper()
	document, err := Generate(registry)
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	return document
}

func newOperation() Operation {
	return Operation{
		ID:        "health.get",
		Method:    MethodGet,
		Path:      "/health",
		Responses: []Response{{Status: 200, Description: "ok"}},
	}
}

func withParameter(required bool) Operation {
	operation := baseOperation()
	operation.Parameters = append(operation.Parameters, Parameter{
		Name:     "limit",
		In:       LocationQuery,
		Required: required,
		Schema:   Schema{Kind: SchemaInteger},
	})
	return operation
}

func TestDiffRules(t *testing.T) {
	requiredParam := withParameter(true)
	optionalParam := withParameter(false)
	requestWithForm := baseOperation()
	requestWithForm.Request = append(requestWithForm.Request, MediaType{Type: "application/x-www-form-urlencoded", Schema: ref("Payload")})
	responseWithExtraStatus := baseOperation()
	responseWithExtraStatus.Responses = append(responseWithExtraStatus.Responses, Response{Status: 202, Description: "accepted"})
	responseWithExtraMedia := baseOperation()
	responseWithExtraMedia.Responses[0].Content = append(responseWithExtraMedia.Responses[0].Content, MediaType{Type: "text/plain", Schema: Schema{Kind: SchemaString}})
	secured := baseOperation()
	secured.Security = []SecurityRequirement{{Scheme: "bearerAuth"}}
	renamed := baseOperation()
	renamed.ID = "items.new"

	otherComponents := append(baseComponents(), Component{Name: "Other", Schema: Schema{Kind: SchemaString}})
	refChanged := baseOperation()
	refChanged.Request[0].Schema = ref("Other")

	responseInline := baseOperation()
	responseInline.Request = nil
	responseInline.Responses[0].Content[0].Schema = Schema{
		Kind:       SchemaObject,
		Properties: []Property{{Name: "name", Schema: Schema{Kind: SchemaString}}},
		Required:   []string{"name"},
	}
	responseInlineNext := responseInline
	responseInlineNext.Responses = slices.Clone(responseInline.Responses)
	responseInlineNext.Responses[0].Content = slices.Clone(responseInline.Responses[0].Content)
	responseInlineNext.Responses[0].Content[0].Schema.Properties = append(
		slices.Clone(responseInline.Responses[0].Content[0].Schema.Properties),
		Property{Name: "createdAt", Schema: Schema{Kind: SchemaString}},
	)

	tests := []struct {
		name     string
		wantPath string
		old      Registry
		next     Registry
		want     Compatibility
	}{
		{
			name:     "operation added",
			old:      registryOf(baseOperation(), baseComponents()),
			next:     registryWithOperations(baseComponents(), baseOperation(), newOperation()),
			want:     Compatible,
			wantPath: "/health",
		},
		{
			name:     "operation removed",
			old:      registryOf(baseOperation(), baseComponents()),
			next:     registryOf(newOperation(), baseComponents()),
			want:     Breaking,
			wantPath: "/items",
		},
		{
			name:     "operation id renamed",
			old:      registryOf(baseOperation(), baseComponents()),
			next:     registryOf(renamed, baseComponents()),
			want:     Breaking,
			wantPath: ".operationId",
		},
		{
			name:     "optional parameter added",
			old:      registryOf(baseOperation(), baseComponents()),
			next:     registryOf(optionalParam, baseComponents()),
			want:     Compatible,
			wantPath: ".parameters.query.limit",
		},
		{
			name:     "required parameter added",
			old:      registryOf(baseOperation(), baseComponents()),
			next:     registryOf(requiredParam, baseComponents()),
			want:     Breaking,
			wantPath: ".parameters.query.limit",
		},
		{
			name:     "parameter removed",
			old:      registryOf(optionalParam, baseComponents()),
			next:     registryOf(baseOperation(), baseComponents()),
			want:     Breaking,
			wantPath: ".parameters.query.limit",
		},
		{
			name:     "parameter made required",
			old:      registryOf(optionalParam, baseComponents()),
			next:     registryOf(requiredParam, baseComponents()),
			want:     Breaking,
			wantPath: ".parameters.query.limit.required",
		},
		{
			name:     "parameter made optional",
			old:      registryOf(requiredParam, baseComponents()),
			next:     registryOf(optionalParam, baseComponents()),
			want:     Compatible,
			wantPath: ".parameters.query.limit.required",
		},
		{
			name:     "request media type added",
			old:      registryOf(baseOperation(), baseComponents()),
			next:     registryOf(requestWithForm, baseComponents()),
			want:     Compatible,
			wantPath: "requestBody.application/x-www-form-urlencoded",
		},
		{
			name:     "request media type removed",
			old:      registryOf(requestWithForm, baseComponents()),
			next:     registryOf(baseOperation(), baseComponents()),
			want:     Breaking,
			wantPath: "requestBody.application/x-www-form-urlencoded",
		},
		{
			name:     "response status added",
			old:      registryOf(baseOperation(), baseComponents()),
			next:     registryOf(responseWithExtraStatus, baseComponents()),
			want:     Compatible,
			wantPath: ".responses.202",
		},
		{
			name:     "response status removed",
			old:      registryOf(responseWithExtraStatus, baseComponents()),
			next:     registryOf(baseOperation(), baseComponents()),
			want:     Breaking,
			wantPath: ".responses.202",
		},
		{
			name:     "response media type added",
			old:      registryOf(baseOperation(), baseComponents()),
			next:     registryOf(responseWithExtraMedia, baseComponents()),
			want:     Compatible,
			wantPath: ".responses.200.content.text/plain",
		},
		{
			name:     "response media type removed",
			old:      registryOf(responseWithExtraMedia, baseComponents()),
			next:     registryOf(baseOperation(), baseComponents()),
			want:     Breaking,
			wantPath: ".responses.200.content.text/plain",
		},
		{
			name:     "security requirement added",
			old:      registryOf(baseOperation(), baseComponents()),
			next:     registryOf(secured, baseComponents()),
			want:     Breaking,
			wantPath: ".security.bearerAuth",
		},
		{
			name:     "security requirement removed",
			old:      registryOf(secured, baseComponents()),
			next:     registryOf(baseOperation(), baseComponents()),
			want:     Compatible,
			wantPath: ".security.bearerAuth",
		},
		{
			name:     "schema kind changed",
			old:      registryOf(baseOperation(), baseComponents()),
			next:     registryOf(baseOperation(), []Component{{Name: "Payload", Schema: Schema{Kind: SchemaString}}}),
			want:     Breaking,
			wantPath: "components.Payload.kind",
		},
		{
			name:     "reference changed",
			old:      registryOf(baseOperation(), baseComponents()),
			next:     registryOf(refChanged, otherComponents),
			want:     Breaking,
			wantPath: "requestBody.application/json.schema.ref",
		},
		{
			name: "format changed",
			old:  registryOf(baseOperation(), baseComponents()),
			next: registryOf(baseOperation(), []Component{{Name: "Payload", Schema: Schema{
				Kind:       SchemaObject,
				Properties: []Property{{Name: "name", Schema: Schema{Kind: SchemaString, Format: "uuid"}}},
				Required:   []string{"name"},
			}}}),
			want:     Breaking,
			wantPath: "components.Payload.properties.name.format",
		},
		{
			name: "nullable narrowed",
			old: registryOf(baseOperation(), []Component{{Name: "Payload", Schema: Schema{
				Kind:       SchemaObject,
				Properties: []Property{{Name: "name", Schema: Schema{Kind: SchemaString, Nullable: true}}},
			}}}),
			next: registryOf(baseOperation(), []Component{{Name: "Payload", Schema: Schema{
				Kind:       SchemaObject,
				Properties: []Property{{Name: "name", Schema: Schema{Kind: SchemaString}}},
			}}}),
			want:     Breaking,
			wantPath: "components.Payload.properties.name.nullable",
		},
		{
			name: "nullable widened",
			old: registryOf(baseOperation(), []Component{{Name: "Payload", Schema: Schema{
				Kind:       SchemaObject,
				Properties: []Property{{Name: "name", Schema: Schema{Kind: SchemaString}}},
			}}}),
			next: registryOf(baseOperation(), []Component{{Name: "Payload", Schema: Schema{
				Kind:       SchemaObject,
				Properties: []Property{{Name: "name", Schema: Schema{Kind: SchemaString, Nullable: true}}},
			}}}),
			want:     Compatible,
			wantPath: "components.Payload.properties.name.nullable",
		},
		{
			name: "optional request property added",
			old:  registryOf(baseOperation(), baseComponents()),
			next: registryOf(baseOperation(), []Component{{Name: "Payload", Schema: Schema{
				Kind: SchemaObject,
				Properties: []Property{
					{Name: "name", Schema: Schema{Kind: SchemaString}},
					{Name: "nickname", Schema: Schema{Kind: SchemaString}},
				},
				Required: []string{"name"},
			}}}),
			want:     Compatible,
			wantPath: "components.Payload.properties.nickname",
		},
		{
			name: "required request property added",
			old:  registryOf(baseOperation(), baseComponents()),
			next: registryOf(baseOperation(), []Component{{Name: "Payload", Schema: Schema{
				Kind: SchemaObject,
				Properties: []Property{
					{Name: "name", Schema: Schema{Kind: SchemaString}},
					{Name: "email", Schema: Schema{Kind: SchemaString}},
				},
				Required: []string{"name", "email"},
			}}}),
			want:     Breaking,
			wantPath: "components.Payload.properties.email",
		},
		{
			name: "property removed",
			old:  registryOf(baseOperation(), baseComponents()),
			next: registryOf(baseOperation(), []Component{{Name: "Payload", Schema: Schema{
				Kind: SchemaObject,
			}}}),
			want:     Breaking,
			wantPath: "components.Payload.properties.name",
		},
		{
			name:     "response property added",
			old:      registryOf(responseInline, baseComponents()),
			next:     registryOf(responseInlineNext, baseComponents()),
			want:     Compatible,
			wantPath: "responses.200.content.application/json.schema.properties.createdAt",
		},
		{
			name:     "array item schema changed",
			old:      registryOf(baseOperation(), []Component{{Name: "Payload", Schema: Schema{Kind: SchemaArray, Items: &Schema{Kind: SchemaString}}}}),
			next:     registryOf(baseOperation(), []Component{{Name: "Payload", Schema: Schema{Kind: SchemaArray, Items: &Schema{Kind: SchemaInteger}}}}),
			want:     Breaking,
			wantPath: "components.Payload.items.kind",
		},
		{
			name:     "enum value added",
			old:      registryOf(baseOperation(), enumComponents([]string{"admin"})),
			next:     registryOf(baseOperation(), enumComponents([]string{"admin", "member"})),
			want:     Breaking,
			wantPath: "components.Payload.properties.role.enum",
		},
		{
			name:     "enum value removed",
			old:      registryOf(baseOperation(), enumComponents([]string{"admin", "member"})),
			next:     registryOf(baseOperation(), enumComponents([]string{"admin"})),
			want:     Breaking,
			wantPath: "components.Payload.properties.role.enum",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			oldDocument := documentOf(t, test.old)
			nextDocument := documentOf(t, test.next)
			report, err := Diff(oldDocument, nextDocument)
			if err != nil {
				t.Fatalf("Diff: %v", err)
			}
			if got := report.IsCompatible(); got != (test.want == Compatible) {
				t.Fatalf("IsCompatible() = %v, want %v; changes: %+v", got, test.want, report.Changes)
			}
			if err := report.Err(); (err == nil) != (test.want == Compatible) {
				t.Fatalf("Err() = %v, want compatibility %v", err, test.want)
			}
			if test.want == Breaking {
				if err := report.Err(); !errors.Is(err, ErrIncompatible) {
					t.Fatalf("Err() = %v, want ErrIncompatible", err)
				}
			}
			if !hasChange(report.Changes, test.want, test.wantPath) {
				t.Fatalf("no %v change at %q; changes: %+v", test.want, test.wantPath, report.Changes)
			}
		})
	}
}

func enumComponents(values []string) []Component {
	return []Component{{
		Name: "Payload",
		Schema: Schema{
			Kind: SchemaObject,
			Properties: []Property{
				{Name: "role", Schema: Schema{Kind: SchemaString, Enum: values}},
			},
			Required: []string{"role"},
		},
	}}
}

func hasChange(changes []Change, compatibility Compatibility, pathFragment string) bool {
	for _, change := range changes {
		if change.Compatibility == compatibility && strings.Contains(change.Path, pathFragment) {
			return true
		}
	}
	return false
}

func TestDiffRejectsInvalidDocuments(t *testing.T) {
	valid := documentOf(t, registryOf(baseOperation(), baseComponents()))
	invalid := valid
	invalid.OpenAPI = testVersion()
	if _, err := Diff(valid, invalid); !errors.Is(err, ErrInvalid) {
		t.Fatalf("Diff error = %v, want ErrInvalid", err)
	}
}

func TestDiffBreakingIsInDocumentOrder(t *testing.T) {
	old := documentOf(t, registryOf(baseOperation(), baseComponents()))
	next := documentOf(t, registryOf(newOperation(), baseComponents()))
	report, err := Diff(old, next)
	if err != nil {
		t.Fatalf("Diff: %v", err)
	}
	breaking := report.Breaking()
	if len(breaking) == 0 {
		t.Fatal("expected a breaking change")
	}
	if !strings.Contains(breaking[0].Path, "/items") {
		t.Fatalf("first breaking change = %q, want the removed operation", breaking[0].Path)
	}
}

func TestAddingRequiredRequestFieldIsBreaking(t *testing.T) {
	oldDocument := documentOf(t, registryOf(baseOperation(), baseComponents()))
	nextDocument := documentOf(t, registryOf(baseOperation(), []Component{{Name: "Payload", Schema: Schema{
		Kind: SchemaObject,
		Properties: []Property{
			{Name: "name", Schema: Schema{Kind: SchemaString}},
			{Name: "email", Schema: Schema{Kind: SchemaString, Format: "email"}},
		},
		Required: []string{"name", "email"},
	}}}))
	report, err := Diff(oldDocument, nextDocument)
	if err != nil {
		t.Fatalf("Diff: %v", err)
	}
	if report.IsCompatible() {
		t.Fatal("adding a required request field was reported compatible")
	}
	found := false
	for _, change := range report.Breaking() {
		if change.Path == "components.Payload.properties.email" && change.Kind == ChangeAdded {
			found = true
		}
	}
	if !found {
		t.Fatalf("no breaking added property change for email; changes: %+v", report.Changes)
	}
}
