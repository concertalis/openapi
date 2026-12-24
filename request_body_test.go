package openapi

import (
	"context"
	"testing"

	httpx "github.com/concertalis/http"
)

type rbResponse struct {
	OK bool `json:"ok"`
}

type rbPathOnly struct {
	ID string `path:"id"`
}

type rbPathAndBody struct {
	ID   string `path:"id"`
	Name string `json:"name"`
}

type rbQueryOnly struct {
	Limit string `query:"limit"`
}

type rbEmpty struct{}

type rbMap map[string]string

func TestDescriptorRequestBodyWithRealRouter(t *testing.T) {
	router := httpx.NewRouter(httpx.Config{})
	noop := func(context.Context, rbPathOnly) (rbResponse, error) { return rbResponse{}, nil }
	router.Get[rbPathOnly, rbResponse]("/users/{id}", noop).Name("path.only")
	router.Post[rbPathAndBody, rbResponse]("/users/{id}/body", func(context.Context, rbPathAndBody) (rbResponse, error) {
		return rbResponse{}, nil
	}).Name("path.and.body")
	router.Get[rbQueryOnly, rbResponse]("/search", func(context.Context, rbQueryOnly) (rbResponse, error) {
		return rbResponse{}, nil
	}).Name("query.only")
	router.Get[rbEmpty, rbResponse]("/ping", func(context.Context, rbEmpty) (rbResponse, error) {
		return rbResponse{}, nil
	}).Name("empty.get")
	router.Post[rbMap, rbResponse]("/map", func(context.Context, rbMap) (rbResponse, error) {
		return rbResponse{}, nil
	}).Name("map.post")
	if err := router.Validate(); err != nil {
		t.Fatalf("router.Validate: %v", err)
	}

	document, err := GenerateFromDescriptors(router.Descriptors(), nil, Info{
		Title:   "Request bodies",
		Version: testVersion(),
	})
	if err != nil {
		t.Fatalf("GenerateFromDescriptors: %v", err)
	}
	byID := make(map[string]Operation, len(document.Operations))
	for _, operation := range document.Operations {
		byID[operation.ID] = operation
	}

	wantBodies := map[string]int{
		"path.only":     0,
		"path.and.body": 1,
		"query.only":    0,
		"empty.get":     0,
		"map.post":      1,
	}
	for id, want := range wantBodies {
		operation, ok := byID[id]
		if !ok {
			t.Fatalf("operation %q missing from %+v", id, byID)
		}
		if got := len(operation.Request); got != want {
			t.Errorf("%s: request media types = %d, want %d (%+v)", id, got, want, operation.Request)
		}
	}
	if got := byID["path.and.body"].Request; len(got) != 1 || got[0].Type != "application/json" {
		t.Errorf("path.and.body request = %+v, want application/json", got)
	}
	if got := byID["map.post"].Request; len(got) != 1 || got[0].Type != "application/json" {
		t.Errorf("map.post request = %+v, want application/json", got)
	}
}

func TestDescriptorRequestBodyRules(t *testing.T) {
	tests := []struct {
		name     string
		method   string
		pattern  string
		wantType string
		request  httpx.RequestDescriptor
		wantBody bool
	}{
		{
			name:     "sources without a body suppress the body",
			method:   "POST",
			pattern:  "/path-only",
			request:  httpx.RequestDescriptor{DTO: "Thing", Sources: []httpx.Source{httpx.SourcePath}},
			wantBody: false,
		},
		{
			name:    "body source without content types publishes json",
			method:  "POST",
			pattern: "/body-source",
			request: httpx.RequestDescriptor{
				DTO:     "Thing",
				Sources: []httpx.Source{httpx.SourceBody},
			},
			wantBody: true,
			wantType: "application/json",
		},
		{
			name:    "multipart source without content types publishes a form",
			method:  "POST",
			pattern: "/upload",
			request: httpx.RequestDescriptor{
				DTO:     "Upload",
				Sources: []httpx.Source{httpx.SourceMultipart},
			},
			wantBody: true,
			wantType: "multipart/form-data",
		},
		{
			name:     "empty struct without sources has no body",
			method:   "POST",
			pattern:  "/empty",
			request:  httpx.RequestDescriptor{DTO: "struct {}"},
			wantBody: false,
		},
		{
			name:     "get without sources keeps no body",
			method:   "GET",
			pattern:  "/get",
			request:  httpx.RequestDescriptor{DTO: "Thing"},
			wantBody: false,
		},
		{
			name:     "head without sources keeps no body",
			method:   "HEAD",
			pattern:  "/head",
			request:  httpx.RequestDescriptor{DTO: "Thing"},
			wantBody: false,
		},
		{
			name:     "post without sources keeps today's json body",
			method:   "POST",
			pattern:  "/post",
			request:  httpx.RequestDescriptor{DTO: "Thing"},
			wantBody: true,
			wantType: "application/json",
		},
		{
			name:     "explicit content type publishes a body",
			method:   "POST",
			pattern:  "/typed",
			request:  httpx.RequestDescriptor{DTO: "Thing", ContentTypes: []string{"application/xml"}},
			wantBody: true,
			wantType: "application/xml",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			descriptors := []httpx.RouteDescriptor{{
				Name:    "test.route",
				Method:  test.method,
				Pattern: test.pattern,
				Request: test.request,
				Response: httpx.ResponseDescriptor{
					DTO:          "Result",
					Statuses:     []int{200},
					ContentTypes: []string{"application/json"},
				},
			}}
			document, err := GenerateFromDescriptors(descriptors, nil, Info{
				Title:   "Rules",
				Version: testVersion(),
			})
			if err != nil {
				t.Fatalf("GenerateFromDescriptors: %v", err)
			}
			request := document.Operations[0].Request
			if got := len(request) > 0; got != test.wantBody {
				t.Fatalf("has body = %v, want %v (%+v)", got, test.wantBody, request)
			}
			if test.wantType != "" && request[0].Type != test.wantType {
				t.Fatalf("content type = %q, want %q", request[0].Type, test.wantType)
			}
		})
	}
}
