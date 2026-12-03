package openapi

import (
	"errors"
	"strings"
	"testing"
)

func contractDocument(t *testing.T) Document {
	t.Helper()
	registry := Registry{
		Info: Info{Title: "Users", Version: testVersion()},
		Components: []Component{
			{
				Name: "User",
				Schema: Schema{
					Kind: SchemaObject,
					Properties: []Property{
						{Name: "id", Schema: Schema{Kind: SchemaInteger}},
						{Name: "email", Schema: Schema{Kind: SchemaString, Format: "email"}},
						{Name: "role", Schema: Schema{Kind: SchemaString, Enum: []string{"admin", "member"}}},
						{Name: "nickname", Schema: Schema{Kind: SchemaString, Nullable: true}},
						{Name: "tags", Schema: Schema{Kind: SchemaArray, Items: &Schema{Kind: SchemaString}}},
					},
					Required: []string{"id", "email", "role"},
				},
			},
		},
		Operations: []Operation{{
			ID:     "users.show",
			Method: MethodGet,
			Path:   "/users/{id}",
			Parameters: []Parameter{
				{Name: "id", In: LocationPath, Required: true, Schema: Schema{Kind: SchemaInteger}},
			},
			Responses: []Response{
				{
					Status:      200,
					Description: "The user",
					Content:     []MediaType{{Type: "application/json", Schema: ref("User")}},
				},
				{
					Status:      500,
					Description: "Unhandled",
					Content:     []MediaType{{Type: "application/json", Schema: Schema{Kind: SchemaUnknown}}},
				},
				{
					Status:      204,
					Description: "No content",
				},
			},
		}},
	}
	document, err := Generate(registry)
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	return document
}

func TestValidateResponseAcceptsConformingBody(t *testing.T) {
	document := contractDocument(t)
	body := []byte(`{"id":1,"email":"ada@example.com","role":"admin","nickname":null,"tags":["a","b"]}`)
	if err := document.ValidateResponse("users.show", 200, body); err != nil {
		t.Fatalf("ValidateResponse: %v", err)
	}
}

func TestValidateResponseRejectsViolatingBody(t *testing.T) {
	document := contractDocument(t)
	tests := []struct {
		name string
		body string
		path string
	}{
		{
			name: "wrong property type",
			body: `{"id":"1","email":"ada@example.com","role":"admin"}`,
			path: "body.id",
		},
		{
			name: "missing required property",
			body: `{"email":"ada@example.com","role":"admin"}`,
			path: "body.id",
		},
		{
			name: "value outside enum",
			body: `{"id":1,"email":"ada@example.com","role":"owner"}`,
			path: "body.role",
		},
		{
			name: "wrong array item type",
			body: `{"id":1,"email":"ada@example.com","role":"admin","tags":[1]}`,
			path: "body.tags[0]",
		},
		{
			name: "null for a non-nullable property",
			body: `{"id":1,"email":null,"role":"admin"}`,
			path: "body.email",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := document.ValidateResponse("users.show", 200, []byte(test.body))
			if err == nil {
				t.Fatal("ValidateResponse accepted a violating body")
			}
			if !errors.Is(err, ErrInvalid) {
				t.Fatalf("error = %v, want ErrInvalid", err)
			}
			if !strings.Contains(err.Error(), test.path) {
				t.Fatalf("error %q does not name %q", err, test.path)
			}
		})
	}
}

func TestValidateResponseUnknownSchemaAcceptsAnyBody(t *testing.T) {
	document := contractDocument(t)
	if err := document.ValidateResponse("users.show", 500, []byte(`{"anything":[1,2,3]}`)); err != nil {
		t.Fatalf("ValidateResponse on unknown schema: %v", err)
	}
}

func TestValidateResponseRejectsMissingContract(t *testing.T) {
	document := contractDocument(t)
	tests := []struct {
		name        string
		operationID string
		body        string
		want        string
		status      int
	}{
		{name: "unknown operation", operationID: "users.missing", status: 200, body: `{}`, want: "operation"},
		{name: "undeclared status", operationID: "users.show", status: 418, body: `{}`, want: "status"},
		{name: "no json media type", operationID: "users.show", status: 204, body: `{}`, want: "response.content"},
		{name: "malformed json", operationID: "users.show", status: 200, body: `{`, want: "body"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := document.ValidateResponse(test.operationID, test.status, []byte(test.body))
			if !errors.Is(err, ErrInvalid) {
				t.Fatalf("error = %v, want ErrInvalid", err)
			}
			if !strings.Contains(err.Error(), test.want) {
				t.Fatalf("error %q does not name %q", err, test.want)
			}
		})
	}
}
