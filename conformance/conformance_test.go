package conformance_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/concertalis/openapi"
	"github.com/concertalis/openapi/conformance"
)

func testDocument(t *testing.T) openapi.Document {
	t.Helper()
	document, err := openapi.Generate(openapi.Registry{
		Info: openapi.Info{Title: "Users", Version: openapi.SchemaVersion{Major: 1}},
		Components: []openapi.Component{{
			Name: "User",
			Schema: openapi.Schema{
				Kind:       openapi.SchemaObject,
				Properties: []openapi.Property{{Name: "id", Schema: openapi.Schema{Kind: openapi.SchemaInteger}}},
				Required:   []string{"id"},
			},
		}},
		Operations: []openapi.Operation{{
			ID:     "users.show",
			Method: openapi.MethodGet,
			Path:   "/users/{id}",
			Parameters: []openapi.Parameter{
				{Name: "id", In: openapi.LocationPath, Required: true, Schema: openapi.Schema{Kind: openapi.SchemaInteger}},
			},
			Responses: []openapi.Response{{
				Status:      200,
				Description: "The user",
				Content: []openapi.MediaType{{
					Type:   "application/json",
					Schema: openapi.Schema{Kind: openapi.SchemaReference, Ref: "User"},
				}},
			}},
		}},
	})
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	return document
}

func TestCheckDocumentAcceptsValidDocument(t *testing.T) {
	if err := conformance.CheckDocument(testDocument(t)); err != nil {
		t.Fatalf("CheckDocument: %v", err)
	}
}

func TestCheckDocumentRejectsInvalidDocument(t *testing.T) {
	document := testDocument(t)
	document.OpenAPI = openapi.SchemaVersion{Major: 3, Minor: 0, Patch: 3}
	err := conformance.CheckDocument(document)
	if err == nil {
		t.Fatal("CheckDocument accepted an invalid document")
	}
	if !errors.Is(err, openapi.ErrInvalid) {
		t.Fatalf("error = %v, want ErrInvalid", err)
	}
}

func TestCheckDeterminismIsStable(t *testing.T) {
	if err := conformance.CheckDeterminism(testDocument(t)); err != nil {
		t.Fatalf("CheckDeterminism: %v", err)
	}
}

func TestCheckResponseAcceptsConformingBody(t *testing.T) {
	if err := conformance.CheckResponse(testDocument(t), "users.show", 200, []byte(`{"id":1}`)); err != nil {
		t.Fatalf("CheckResponse: %v", err)
	}
}

func TestCheckResponseRejectsViolatingBody(t *testing.T) {
	err := conformance.CheckResponse(testDocument(t), "users.show", 200, []byte(`{"id":"one"}`))
	if !errors.Is(err, openapi.ErrInvalid) {
		t.Fatalf("error = %v, want ErrInvalid", err)
	}
	if !strings.Contains(err.Error(), "users.show 200") || !strings.Contains(err.Error(), "body.id") {
		t.Fatalf("error %q does not name the operation and field", err)
	}
}
