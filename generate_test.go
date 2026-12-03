package openapi

import (
	"bytes"
	"encoding/json/jsontext"
	"errors"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	httpx "github.com/concertalis/http"
)

var updateGolden = flag.Bool("update", false, "rewrite golden files")

func testVersion() SchemaVersion {
	return SchemaVersion{Major: 1, Minor: 0, Patch: 0}
}

func ref(name string) Schema { return Schema{Kind: SchemaReference, Ref: name} }

// sampleRegistry exercises every schema kind the generator emits, plus
// parameters, media types, security, examples and error responses.
func sampleRegistry() Registry {
	user := Component{
		Name: "User",
		Schema: Schema{
			Kind: SchemaObject,
			Properties: []Property{
				{Name: "id", Schema: Schema{Kind: SchemaInteger, Format: "int64"}},
				{Name: "email", Schema: Schema{Kind: SchemaString, Format: "email"}},
				{Name: "name", Schema: Schema{Kind: SchemaString, Nullable: true}},
				{Name: "role", Schema: Schema{Kind: SchemaString, Enum: []string{"admin", "member"}}},
				{Name: "tags", Schema: Schema{Kind: SchemaArray, Items: &Schema{Kind: SchemaString}}},
			},
			Required: []string{"id", "email", "role"},
		},
	}
	problem := Component{
		Name: "Problem",
		Schema: Schema{
			Kind: SchemaObject,
			Properties: []Property{
				{Name: "title", Schema: Schema{Kind: SchemaString}},
				{Name: "status", Schema: Schema{Kind: SchemaInteger}},
			},
			Required: []string{"title", "status"},
		},
	}

	operations := []Operation{
		{
			ID:      "users.show",
			Method:  MethodGet,
			Path:    "/users/{id}",
			Summary: "Show one user",
			Parameters: []Parameter{
				{Name: "id", In: LocationPath, Required: true, Schema: Schema{Kind: SchemaInteger, Format: "int64"}},
				{Name: "expand", In: LocationQuery, Schema: Schema{Kind: SchemaArray, Items: &Schema{Kind: SchemaString}}},
			},
			Responses: []Response{
				{
					Status:      200,
					Description: "The user",
					Content: []MediaType{{
						Type:    "application/json",
						Schema:  ref("User"),
						Example: []byte(`{"id":1,"email":"ada@example.com","role":"admin"}`),
					}},
				},
				{
					Status:      404,
					Description: "Not found",
					Content:     []MediaType{{Type: "application/json", Schema: ref("Problem")}},
				},
				{
					Status:      500,
					Description: "Unhandled",
					Content:     []MediaType{{Type: "application/json", Schema: Schema{Kind: SchemaUnknown}}},
				},
			},
			Security: []SecurityRequirement{{Scheme: "bearerAuth", Scopes: []string{"users.read"}}},
		},
		{
			ID:      "users.create",
			Method:  MethodPost,
			Path:    "/users",
			Summary: "Create a user",
			Request: []MediaType{{
				Type:    "application/json",
				Schema:  ref("User"),
				Example: []byte(`{"email":"ada@example.com","role":"member"}`),
			}},
			Responses: []Response{
				{
					Status:      201,
					Description: "Created",
					Content:     []MediaType{{Type: "application/json", Schema: ref("User")}},
				},
				{
					Status:      422,
					Description: "Invalid request",
					Content:     []MediaType{{Type: "application/json", Schema: ref("Problem")}},
				},
			},
			Security: []SecurityRequirement{{Scheme: "bearerAuth", Scopes: []string{"users.write"}}},
		},
		{
			ID:         "users.delete",
			Method:     MethodDelete,
			Path:       "/users/{id}",
			Summary:    "Delete a user",
			Deprecated: true,
			Parameters: []Parameter{
				{Name: "id", In: LocationPath, Required: true, Schema: Schema{Kind: SchemaInteger, Format: "int64"}},
			},
			Responses: []Response{{Status: 204, Description: "Deleted"}},
			Security:  []SecurityRequirement{{Scheme: "bearerAuth", Scopes: []string{"users.delete"}}},
		},
	}

	return Registry{
		Info: Info{
			Title:       "Concertalis Users",
			Description: "Users and their roles.",
			Version:     testVersion(),
		},
		Components: []Component{user, problem},
		Operations: operations,
	}
}

func mustGenerate(t *testing.T, registry Registry) Document {
	t.Helper()
	document, err := Generate(registry)
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	return document
}

func TestGenerateGolden(t *testing.T) {
	document := mustGenerate(t, sampleRegistry())
	first, err := document.JSON()
	if err != nil {
		t.Fatalf("JSON: %v", err)
	}
	second, err := document.JSON()
	if err != nil {
		t.Fatalf("JSON second run: %v", err)
	}
	if !bytes.Equal(first, second) {
		t.Fatal("JSON is not byte-stable across calls")
	}
	regenerated := mustGenerate(t, sampleRegistry())
	third, err := regenerated.JSON()
	if err != nil {
		t.Fatalf("regenerated JSON: %v", err)
	}
	if !bytes.Equal(first, third) {
		t.Fatal("JSON is not byte-stable across generation runs")
	}
	if !jsontext.Value(first).IsValid() {
		t.Fatal("generated document is not valid JSON")
	}

	golden := filepath.Join("testdata", "openapi", "document.json")
	if *updateGolden {
		if mkErr := os.MkdirAll(filepath.Dir(golden), 0o755); mkErr != nil {
			t.Fatalf("mkdir: %v", mkErr)
		}
		if writeErr := os.WriteFile(golden, first, 0o644); writeErr != nil {
			t.Fatalf("write golden: %v", writeErr)
		}
	}
	want, err := os.ReadFile(golden)
	if err != nil {
		t.Fatalf("read golden (run go test -run TestGenerateGolden -update): %v", err)
	}
	if !bytes.Equal(first, want) {
		t.Fatalf("generated document differs from %s:\n--- got ---\n%s\n--- want ---\n%s", golden, first, want)
	}
}

func TestGenerateFreezesInput(t *testing.T) {
	registry := sampleRegistry()
	document := mustGenerate(t, registry)
	before, err := document.JSON()
	if err != nil {
		t.Fatalf("JSON before mutation: %v", err)
	}

	registry.Operations[0].ID = "users.changed"
	registry.Components[0].Schema.Properties[0].Name = "changed"
	registry.Components[0].Schema.Required[0] = "changed"
	registry.Operations[0].Parameters[0].Schema.Format = "uuid"
	registry.Operations[0].Responses[1].Content[0].Schema.Ref = "Problem"
	registry.Operations[0].Security[0].Scopes[0] = "changed"

	after, err := document.JSON()
	if err != nil {
		t.Fatalf("JSON after mutation: %v", err)
	}
	if !bytes.Equal(before, after) {
		t.Fatal("mutating the registry changed the generated document")
	}
}

func TestGenerateReportsSchemaNameCollision(t *testing.T) {
	registry := sampleRegistry()
	registry.Components = append(registry.Components, Component{
		Name:   "User",
		Schema: Schema{Kind: SchemaObject, Properties: []Property{{Name: "other", Schema: Schema{Kind: SchemaString}}}},
	})
	_, err := Generate(registry)
	if !errors.Is(err, ErrInvalid) {
		t.Fatalf("Generate error = %v, want ErrInvalid", err)
	}
	var validation *ValidationError
	if !errors.As(err, &validation) {
		t.Fatalf("error %v is not *ValidationError", err)
	}
	if validation.Field != "components[2].name" {
		t.Fatalf("Field = %q, want components[2].name", validation.Field)
	}
	if !strings.Contains(validation.Problem, "schema-name collision") {
		t.Fatalf("Problem = %q, want a schema-name collision diagnostic", validation.Problem)
	}
}

func TestGenerateRejectsInvalidInput(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*Registry)
		field  string
	}{
		{
			name:   "zero version",
			mutate: func(r *Registry) { r.Info.Version = SchemaVersion{} },
			field:  "info.version",
		},
		{
			name:   "empty title",
			mutate: func(r *Registry) { r.Info.Title = " " },
			field:  "info.title",
		},
		{
			name:   "lower-case method",
			mutate: func(r *Registry) { r.Operations[0].Method = "get" },
			field:  "method",
		},
		{
			name:   "missing path parameter",
			mutate: func(r *Registry) { r.Operations[0].Parameters = r.Operations[0].Parameters[1:] },
			field:  "operation.path",
		},
		{
			name: "dangling reference",
			mutate: func(r *Registry) {
				r.Operations[1].Responses[0].Content[0].Schema.Ref = "Missing"
			},
			field: "schema.ref",
		},
		{
			name:   "unknown schema kind",
			mutate: func(r *Registry) { r.Operations[1].Request[0].Schema = Schema{Kind: 99} },
			field:  "schema.kind",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			registry := sampleRegistry()
			test.mutate(&registry)
			_, err := Generate(registry)
			if !errors.Is(err, ErrInvalid) {
				t.Fatalf("Generate error = %v, want ErrInvalid", err)
			}
			if !strings.Contains(err.Error(), test.field) {
				t.Fatalf("error %q does not name %q", err, test.field)
			}
		})
	}
}

func TestGenerateFromDescriptors(t *testing.T) {
	descriptors := []httpx.RouteDescriptor{
		{
			Name:    "users.show",
			Method:  "GET",
			Pattern: "/users/{id}",
			Request: httpx.RequestDescriptor{},
			Response: httpx.ResponseDescriptor{
				DTO:          "User",
				ErrorSchema:  "Problem",
				Statuses:     []int{200, 404},
				ContentTypes: []string{"application/json"},
			},
			Permissions: []string{"users.read"},
		},
		{
			Method:  "POST",
			Pattern: "/audit",
			Request: httpx.RequestDescriptor{
				DTO:          "AuditEvent",
				ContentTypes: []string{"application/json"},
			},
			Response: httpx.ResponseDescriptor{Statuses: []int{202}},
		},
	}
	components := []Component{
		{Name: "User", Schema: Schema{Kind: SchemaObject, Properties: []Property{{Name: "id", Schema: Schema{Kind: SchemaInteger}}}}},
		{Name: "Problem", Schema: Schema{Kind: SchemaObject, Properties: []Property{{Name: "title", Schema: Schema{Kind: SchemaString}}}}},
	}
	document, err := GenerateFromDescriptors(descriptors, components, Info{
		Title:   "Audit",
		Version: testVersion(),
	})
	if err != nil {
		t.Fatalf("GenerateFromDescriptors: %v", err)
	}
	if len(document.Operations) != 2 {
		t.Fatalf("operations = %d, want 2", len(document.Operations))
	}

	show := document.Operations[0]
	if show.ID != "users.show" || show.Method != MethodGet || show.Path != "/users/{id}" {
		t.Fatalf("unexpected operation: %+v", show)
	}
	if len(show.Parameters) != 1 || show.Parameters[0].Name != "id" || !show.Parameters[0].Required {
		t.Fatalf("path parameters = %+v", show.Parameters)
	}
	if show.Responses[0].Content[0].Schema.Ref != "User" {
		t.Fatalf("200 schema = %+v, want a User reference", show.Responses[0].Content[0].Schema)
	}
	if show.Responses[1].Content[0].Schema.Ref != "Problem" {
		t.Fatalf("404 schema = %+v, want a Problem reference", show.Responses[1].Content[0].Schema)
	}
	if len(show.Security) != 1 || show.Security[0].Scheme != permissionScheme {
		t.Fatalf("security = %+v", show.Security)
	}

	created := document.Operations[1]
	if created.ID != "post.audit" {
		t.Fatalf("derived ID = %q, want post.audit", created.ID)
	}
	if created.Request[0].Schema.Kind != SchemaUnknown {
		t.Fatalf("undeclared DTO schema = %+v, want the unknown marker", created.Request[0].Schema)
	}
}
