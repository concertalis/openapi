package descriptor_test

import (
	"bytes"
	"errors"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/concertalis/contracts"
	httpx "github.com/concertalis/http"
	"github.com/concertalis/openapi"
	"github.com/concertalis/openapi/descriptor"
)

var update = flag.Bool("update", false, "rewrite descriptor/testdata golden files")

func testDocument(t *testing.T) openapi.Document {
	t.Helper()
	document, err := openapi.Generate(openapi.Registry{
		Info: openapi.Info{Title: "Users", Version: openapi.SchemaVersion{Major: 1}},
		Components: []openapi.Component{
			{
				Name: "User",
				Schema: openapi.Schema{
					Kind: openapi.SchemaObject,
					Properties: []openapi.Property{
						{Name: "id", Schema: openapi.Schema{Kind: openapi.SchemaInteger}},
						{Name: "email", Schema: openapi.Schema{Kind: openapi.SchemaString, Format: "email"}},
					},
					Required: []string{"id"},
				},
			},
			{
				Name:   "Role",
				Schema: openapi.Schema{Kind: openapi.SchemaString, Enum: []string{"admin", "member"}},
			},
		},
		Operations: []openapi.Operation{
			{
				ID:      "users.list",
				Method:  openapi.MethodGet,
				Path:    "/users",
				Summary: "List users",
				Responses: []openapi.Response{{
					Status:      200,
					Description: "The users",
					Content: []openapi.MediaType{{
						Type:   "application/json",
						Schema: openapi.Schema{Kind: openapi.SchemaArray, Items: &openapi.Schema{Kind: openapi.SchemaReference, Ref: "User"}},
					}},
				}},
			},
			{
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
			},
		},
	})
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	return document
}

func testRoutes() []httpx.RouteDescriptor {
	return []httpx.RouteDescriptor{{
		Name:    "users.show",
		Method:  "GET",
		Pattern: "/users/{id}",
		Source: httpx.SourceRange{
			File:        "internal/users/routes.go",
			StartLine:   12,
			StartColumn: 2,
			EndLine:     12,
			EndColumn:   61,
		},
	}}
}

func TestFromDocumentEmitsOperationsThenComponents(t *testing.T) {
	descriptors, err := descriptor.FromDocument(testDocument(t))
	if err != nil {
		t.Fatalf("FromDocument: %v", err)
	}
	if len(descriptors) != 4 {
		t.Fatalf("len(descriptors) = %d, want 4", len(descriptors))
	}
	wantIDs := []string{
		"route:users.list",
		"route:users.show",
		"dto:User",
		"dto:Role",
	}
	wantKinds := []descriptor.Kind{
		descriptor.KindRoute,
		descriptor.KindRoute,
		descriptor.KindDTO,
		descriptor.KindDTO,
	}
	for i, got := range descriptors {
		if got.ID != wantIDs[i] {
			t.Errorf("descriptors[%d].ID = %q, want %q", i, got.ID, wantIDs[i])
		}
		if got.Kind != wantKinds[i] {
			t.Errorf("descriptors[%d].Kind = %q, want %q", i, got.Kind, wantKinds[i])
		}
		if got.SchemaVersion != descriptor.SchemaVersion {
			t.Errorf("descriptors[%d].SchemaVersion = %s, want %s", i, got.SchemaVersion, descriptor.SchemaVersion)
		}
		if got.Evidence != descriptor.EvidenceDeclared {
			t.Errorf("descriptors[%d].Evidence = %q, want declared", i, got.Evidence)
		}
		if err := got.Validate(); err != nil {
			t.Errorf("descriptors[%d].Validate: %v", i, err)
		}
	}
	if !descriptors[0].Source.IsZero() {
		t.Errorf("FromDocument invented a source span: %+v", descriptors[0].Source)
	}
}

func TestFromRoutesCarriesTheDescriptorSourceSpan(t *testing.T) {
	descriptors, err := descriptor.FromRoutes(testDocument(t), testRoutes())
	if err != nil {
		t.Fatalf("FromRoutes: %v", err)
	}
	show := descriptors[1]
	if show.Name != "users.show" {
		t.Fatalf("descriptors[1].Name = %q, want users.show", show.Name)
	}
	if show.Source.IsZero() {
		t.Fatal("FromRoutes dropped the route descriptor's source span")
	}
	if show.Source.File != "internal/users/routes.go" || show.Source.StartLine != 12 {
		t.Errorf("Source = %+v, want internal/users/routes.go:12", show.Source)
	}
	if !descriptors[0].Source.IsZero() {
		t.Errorf("unmatched route kept a span it was never given: %+v", descriptors[0].Source)
	}
}

func TestJSONIsByteStable(t *testing.T) {
	descriptors, err := descriptor.FromRoutes(testDocument(t), testRoutes())
	if err != nil {
		t.Fatalf("FromRoutes: %v", err)
	}
	first, err := descriptor.JSON(descriptors)
	if err != nil {
		t.Fatalf("JSON: %v", err)
	}
	second, err := descriptor.JSON(descriptors)
	if err != nil {
		t.Fatalf("JSON again: %v", err)
	}
	if !bytes.Equal(first, second) {
		t.Fatal("descriptor JSON is not byte-stable across two runs")
	}
}

func TestJSONMatchesGolden(t *testing.T) {
	descriptors, err := descriptor.FromRoutes(testDocument(t), testRoutes())
	if err != nil {
		t.Fatalf("FromRoutes: %v", err)
	}
	got, err := descriptor.JSON(descriptors)
	if err != nil {
		t.Fatalf("JSON: %v", err)
	}

	path := filepath.Join("testdata", "descriptors.golden.json")
	if *update {
		if mkdirErr := os.MkdirAll(filepath.Dir(path), 0o755); mkdirErr != nil {
			t.Fatalf("create testdata: %v", mkdirErr)
		}
		if writeErr := os.WriteFile(path, got, 0o644); writeErr != nil {
			t.Fatalf("write golden: %v", writeErr)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read golden: %v", err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("descriptor JSON does not match %s\n--- got ---\n%s\n--- want ---\n%s", path, got, want)
	}
}

func TestNodeKindsMatchIntelligenceADR(t *testing.T) {
	path := filepath.Join("..", "..", "intelligence", "docs", "adr", "0001-public-contract.md")
	adr, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		t.Skipf("%s is not checked out; the cross-repo kind check needs the sibling", path)
	}
	if err != nil {
		t.Fatalf("read intelligence ADR: %v", err)
	}
	for _, name := range []string{"NodeRoute", "NodeDTO"} {
		if !bytes.Contains(adr, []byte(name)) {
			t.Errorf("intelligence ADR does not list %s", name)
		}
	}
	if !bytes.Contains(adr, []byte("twenty-six node kinds")) {
		t.Error("intelligence ADR no longer fixes twenty-six node kinds; re-check the mapping")
	}
	if descriptor.KindRoute != "route" {
		t.Errorf("KindRoute = %q, want the literal intelligence spells for NodeRoute", descriptor.KindRoute)
	}
	if descriptor.KindDTO != "DTO" {
		t.Errorf("KindDTO = %q, want the literal intelligence spells for NodeDTO", descriptor.KindDTO)
	}
}

// TestNamesDifferingOnlyInCaseStayDistinct is the reason the ID is not a
// contracts.QualifiedID: lowercasing a name to fit that alphabet collapsed two
// components into one identifier and reported a duplicate that does not exist.
func TestNamesDifferingOnlyInCaseStayDistinct(t *testing.T) {
	document, err := openapi.Generate(openapi.Registry{
		Info: openapi.Info{Title: "Case", Version: openapi.SchemaVersion{Major: 1}},
		Components: []openapi.Component{
			{Name: "User", Schema: openapi.Schema{Kind: openapi.SchemaString}},
			{Name: "user", Schema: openapi.Schema{Kind: openapi.SchemaString}},
		},
	})
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	descriptors, err := descriptor.FromDocument(document)
	if err != nil {
		t.Fatalf("FromDocument rejected two components that differ only in case: %v", err)
	}
	ids := map[string]struct{}{}
	for _, node := range descriptors {
		ids[node.ID] = struct{}{}
	}
	if len(ids) != 2 {
		t.Fatalf("IDs = %v, want dto:User and dto:user", ids)
	}
	for _, want := range []string{"dto:User", "dto:user"} {
		if _, ok := ids[want]; !ok {
			t.Errorf("missing %q in %v", want, ids)
		}
	}
}

func TestValidateRejectsIncompleteDescriptor(t *testing.T) {
	valid := descriptor.Descriptor{
		SchemaVersion: descriptor.SchemaVersion,
		ID:            "route:users.list",
		Kind:          descriptor.KindRoute,
		Name:          "users.list",
		Evidence:      descriptor.EvidenceDeclared,
	}
	if err := valid.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}

	tests := []struct {
		name   string
		mutate func(*descriptor.Descriptor)
		want   string
	}{
		{"zero schema version", func(d *descriptor.Descriptor) { d.SchemaVersion = contracts.SchemaVersion{} }, "schema_version"},
		{"zero id", func(d *descriptor.Descriptor) { d.ID = "" }, "id"},
		{"id without a kind", func(d *descriptor.Descriptor) { d.ID = "users.list" }, "id"},
		{"id for another kind", func(d *descriptor.Descriptor) { d.ID = "dto:users.list" }, "id"},
		{"unknown kind", func(d *descriptor.Descriptor) { d.Kind = "service" }, "kind"},
		{"empty name", func(d *descriptor.Descriptor) { d.Name = " " }, "name"},
		{"unknown evidence", func(d *descriptor.Descriptor) { d.Evidence = "maybe" }, "evidence"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := valid
			test.mutate(&got)
			err := got.Validate()
			if err == nil {
				t.Fatal("Validate accepted an incomplete descriptor")
			}
			if !strings.Contains(err.Error(), test.want) {
				t.Fatalf("error %q does not name %q", err, test.want)
			}
		})
	}
}
