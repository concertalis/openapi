package openapi

import (
	"context"
	"reflect"
	"strings"
	"testing"

	httpx "github.com/concertalis/http"
	"github.com/concertalis/validator"

	alphaStore "github.com/concertalis/openapi/internal/storetest/alpha"
	betaStore "github.com/concertalis/openapi/internal/storetest/beta"
)

type repairUser struct {
	ID int `json:"id"`
}

type repairPage[T any] struct {
	Items []T `json:"items"`
}

func repairOperations(t *testing.T, document Document) map[string]Operation {
	t.Helper()
	operations := make(map[string]Operation, len(document.Operations))
	for _, operation := range document.Operations {
		operations[operation.ID] = operation
	}
	return operations
}

func TestDescriptorListDTOsWithRealRouter(t *testing.T) {
	router := httpx.NewRouter(httpx.Config{})
	router.Get[struct{}, []repairUser]("/users", func(context.Context, struct{}) ([]repairUser, error) {
		return []repairUser{}, nil
	}).Name("list.users")
	router.Get[struct{}, [][]repairUser]("/matrix", func(context.Context, struct{}) ([][]repairUser, error) {
		return [][]repairUser{}, nil
	}).Name("list.matrix")
	router.Get[struct{}, *repairUser]("/maybe", func(context.Context, struct{}) (*repairUser, error) {
		return &repairUser{}, nil
	}).Name("list.maybe")
	router.Get[struct{}, []*repairUser]("/maybe-list", func(context.Context, struct{}) ([]*repairUser, error) {
		return []*repairUser{}, nil
	}).Name("list.maybe.list")
	router.Post[[]repairUser, repairUser]("/bulk", func(context.Context, []repairUser) (repairUser, error) {
		return repairUser{}, nil
	}).Name("list.bulk")
	if err := router.Validate(); err != nil {
		t.Fatalf("router.Validate: %v", err)
	}

	user, err := ResponseComponent[repairUser]()
	if err != nil {
		t.Fatalf("ResponseComponent user: %v", err)
	}
	document, err := GenerateFromDescriptors(router.Descriptors(), []Component{user}, Info{
		Title:   "Lists",
		Version: testVersion(),
	})
	if err != nil {
		t.Fatalf("GenerateFromDescriptors: %v", err)
	}
	operations := repairOperations(t, document)

	list := operations["list.users"].Responses[0].Content[0].Schema
	if list.Kind != SchemaArray || !list.Nullable || list.Items == nil ||
		list.Items.Kind != SchemaReference || list.Items.Ref != user.Name {
		t.Fatalf("list.users schema = %+v, want nullable array of ref %q", list, user.Name)
	}
	matrix := operations["list.matrix"].Responses[0].Content[0].Schema
	if matrix.Kind != SchemaArray || !matrix.Nullable || matrix.Items == nil ||
		matrix.Items.Kind != SchemaArray || !matrix.Items.Nullable ||
		matrix.Items.Items == nil || matrix.Items.Items.Kind != SchemaReference ||
		matrix.Items.Items.Ref != user.Name {
		t.Fatalf("list.matrix schema = %+v, want nullable array of nullable array of ref %q", matrix, user.Name)
	}
	maybe := operations["list.maybe"].Responses[0].Content[0].Schema
	if maybe.Kind != SchemaReference || maybe.Ref != user.Name || !maybe.Nullable {
		t.Fatalf("list.maybe schema = %+v, want nullable ref %q", maybe, user.Name)
	}
	maybeList := operations["list.maybe.list"].Responses[0].Content[0].Schema
	if maybeList.Kind != SchemaArray || !maybeList.Nullable || maybeList.Items == nil ||
		maybeList.Items.Kind != SchemaReference || maybeList.Items.Ref != user.Name || !maybeList.Items.Nullable {
		t.Fatalf("list.maybe.list schema = %+v, want nullable array of nullable ref %q", maybeList, user.Name)
	}
	bulkRequest := operations["list.bulk"].Request[0].Schema
	if bulkRequest.Kind != SchemaArray || !bulkRequest.Nullable || bulkRequest.Items == nil ||
		bulkRequest.Items.Kind != SchemaReference || bulkRequest.Items.Ref != user.Name {
		t.Fatalf("list.bulk request schema = %+v, want nullable array of ref %q", bulkRequest, user.Name)
	}
	if got := operations["list.bulk"].Responses[0].Content[0].Schema.Ref; got != user.Name {
		t.Fatalf("list.bulk response ref = %q, want %q", got, user.Name)
	}

	data, err := document.JSON()
	if err != nil {
		t.Fatalf("JSON: %v", err)
	}
	if !strings.Contains(string(data), `"anyOf"`) {
		t.Fatalf("nullable reference is not rendered as a JSON Schema null alternative:\n%s", data)
	}
	for _, body := range []string{`null`, `[{"id":1}]`} {
		if validateErr := document.ValidateResponse("list.users", 200, []byte(body)); validateErr != nil {
			t.Errorf("list.users rejected %s: %v", body, validateErr)
		}
	}
	for _, body := range []string{`null`, `{"id":1}`} {
		if validateErr := document.ValidateResponse("list.maybe", 200, []byte(body)); validateErr != nil {
			t.Errorf("list.maybe rejected %s: %v", body, validateErr)
		}
	}
	if validateErr := document.ValidateResponse("list.maybe.list", 200, []byte(`[null,{"id":1}]`)); validateErr != nil {
		t.Errorf("list.maybe.list rejected [null,object]: %v", validateErr)
	}

	composites := []struct {
		got  func() (Component, error)
		name string
	}{
		{func() (Component, error) { return ResponseComponent[[]repairUser]() }, "slice"},
		{func() (Component, error) { return ResponseComponent[*repairUser]() }, "pointer"},
		{func() (Component, error) { return ResponseComponent[[][]repairUser]() }, "matrix"},
		{func() (Component, error) { return ResponseComponent[[]*repairUser]() }, "slice of pointers"},
	}
	names := make(map[string]bool, len(composites))
	for _, test := range composites {
		component, componentErr := test.got()
		if componentErr != nil {
			t.Fatalf("ResponseComponent %s: %v", test.name, componentErr)
		}
		if validateErr := component.Validate(); validateErr != nil {
			t.Fatalf("ResponseComponent %s invalid: %v", test.name, validateErr)
		}
		if names[component.Name] {
			t.Fatalf("composite component name %q reused", component.Name)
		}
		names[component.Name] = true
	}

	// A list component on its own still connects to descriptors through the
	// shared derived name when the element component is not declared.
	listComponent, err := ResponseComponent[[]repairUser]()
	if err != nil {
		t.Fatalf("ResponseComponent list: %v", err)
	}
	listDocument, err := GenerateFromDescriptors(router.Descriptors(), []Component{listComponent}, Info{
		Title:   "List component",
		Version: testVersion(),
	})
	if err != nil {
		t.Fatalf("GenerateFromDescriptors list component: %v", err)
	}
	if got := listDocument.Operations; len(got) == 0 {
		t.Fatal("list document has no operations")
	}
	for _, operation := range listDocument.Operations {
		if operation.ID != "list.users" {
			continue
		}
		schema := operation.Responses[0].Content[0].Schema
		if schema.Kind != SchemaReference || schema.Ref != listComponent.Name {
			t.Fatalf("list.users with list component = %+v, want ref %q", schema, listComponent.Name)
		}
	}
}

func TestGenericTypeComponentsWithRealRouter(t *testing.T) {
	router := httpx.NewRouter(httpx.Config{})
	router.Get[struct{}, repairPage[repairUser]]("/pages", func(context.Context, struct{}) (repairPage[repairUser], error) {
		return repairPage[repairUser]{}, nil
	}).Name("pages.list")
	router.Get[struct{}, repairUser]("/users/{id}", func(context.Context, struct{}) (repairUser, error) {
		return repairUser{}, nil
	}).Name("users.show")
	if err := router.Validate(); err != nil {
		t.Fatalf("router.Validate: %v", err)
	}

	user, err := ResponseComponent[repairUser]()
	if err != nil {
		t.Fatalf("ResponseComponent user: %v", err)
	}
	if want := reflect.TypeFor[repairUser]().String(); user.Name != want {
		t.Fatalf("valid user component name = %q, want %q", user.Name, want)
	}
	page, err := ResponseComponent[repairPage[repairUser]]()
	if err != nil {
		t.Fatalf("ResponseComponent page: %v", err)
	}
	if pageErr := page.Validate(); pageErr != nil {
		t.Fatalf("page component invalid: %v", pageErr)
	}
	if page.Name == reflect.TypeFor[repairPage[repairUser]]().String() {
		t.Fatalf("generic component kept its raw Go name %q", page.Name)
	}
	requestPage, err := RequestComponent[repairPage[repairUser]]()
	if err != nil {
		t.Fatalf("RequestComponent page: %v", err)
	}
	if requestPage.Name != page.Name {
		t.Fatalf("request component name = %q, response component name = %q; want one derived name", requestPage.Name, page.Name)
	}

	document, err := GenerateFromDescriptors(router.Descriptors(), []Component{user, page}, Info{
		Title:   "Pages",
		Version: testVersion(),
	})
	if err != nil {
		t.Fatalf("GenerateFromDescriptors: %v", err)
	}
	operations := repairOperations(t, document)
	if got := operations["pages.list"].Responses[0].Content[0].Schema; got.Kind != SchemaReference || got.Ref != page.Name {
		t.Fatalf("pages.list response = %+v, want ref %q", got, page.Name)
	}
	if got := operations["users.show"].Responses[0].Content[0].Schema; got.Kind != SchemaReference || got.Ref != user.Name {
		t.Fatalf("users.show response = %+v, want ref %q", got, user.Name)
	}
	data, err := document.JSON()
	if err != nil {
		t.Fatalf("JSON: %v", err)
	}
	if !strings.Contains(string(data), page.Name) {
		t.Fatalf("document JSON does not name component %q:\n%s", page.Name, data)
	}
}

func TestTwoPackagesWithSameLastNameError(t *testing.T) {
	router := httpx.NewRouter(httpx.Config{})
	router.Get[struct{}, alphaStore.User]("/alpha", func(context.Context, struct{}) (alphaStore.User, error) {
		return alphaStore.User{}, nil
	}).Name("store.alpha")
	router.Get[struct{}, betaStore.User]("/beta", func(context.Context, struct{}) (betaStore.User, error) {
		return betaStore.User{}, nil
	}).Name("store.beta")
	if err := router.Validate(); err != nil {
		t.Fatalf("router.Validate: %v", err)
	}

	alphaComponent, err := ResponseComponent[alphaStore.User]()
	if err != nil {
		t.Fatalf("ResponseComponent alpha: %v", err)
	}
	betaComponent, err := ResponseComponent[betaStore.User]()
	if err != nil {
		t.Fatalf("ResponseComponent beta: %v", err)
	}
	const shared = "store.User"
	if alphaComponent.Name != shared || betaComponent.Name != shared {
		t.Fatalf("component names = %q and %q, want both %q", alphaComponent.Name, betaComponent.Name, shared)
	}
	_, err = GenerateFromDescriptors(router.Descriptors(), []Component{alphaComponent, betaComponent}, Info{
		Title:   "Stores",
		Version: testVersion(),
	})
	if err == nil {
		t.Fatal("two store.User components from different packages were accepted")
	}
	for _, want := range []string{"duplicate component name", shared, "Go types", "packages"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("error %q does not contain %q", err, want)
		}
	}
}

type repairPatternRequest struct {
	Zip      string `json:"zip"`
	Code     string `json:"code"`
	Mixed    string `json:"mixed"`
	NonDigit string `json:"nonDigit"`
	NonWord  string `json:"nonWord"`
	Spaced   string `json:"spaced"`
	Boundary string `json:"boundary"`
}

func TestPatternClassesPublishedWithRealRouter(t *testing.T) {
	router := httpx.NewRouter(httpx.Config{})
	router.Post[repairPatternRequest, repairUser]("/patterns", func(context.Context, repairPatternRequest) (repairUser, error) {
		return repairUser{}, nil
	}).Name("patterns.post")
	if err := router.Validate(); err != nil {
		t.Fatalf("router.Validate: %v", err)
	}

	var rules []validator.Metadata
	for _, rule := range []struct {
		path string
		expr string
	}{
		{"zip", `^\d{5}$`},
		{"code", `^\w+$`},
		{"mixed", `^[\w-]+$`},
		{"nonDigit", `^\D+$`},
		{"nonWord", `^\W+$`},
		{"spaced", `^[^@\s]+@[^@\s]+\.[^@\s]+$`},
		{"boundary", `^\bword\b$`},
	} {
		constraint, err := validator.Pattern(validator.FieldPath(rule.path), rule.expr)
		if err != nil {
			t.Fatalf("validator.Pattern(%q): %v", rule.path, err)
		}
		rules = append(rules, constraint.Metadata())
	}
	component, err := RequestComponent[repairPatternRequest](rules...)
	if err != nil {
		t.Fatalf("RequestComponent: %v", err)
	}
	props := make(map[string]Schema, len(component.Schema.Properties))
	for _, property := range component.Schema.Properties {
		props[property.Name] = property.Schema
	}
	want := map[string]string{
		"zip":      `^\d{5}$`,
		"code":     `^\w+$`,
		"mixed":    `^[\w-]+$`,
		"nonDigit": `^\D+$`,
		"nonWord":  `^\W+$`,
		"spaced":   "",
		"boundary": "",
	}
	for name, pattern := range want {
		if got := props[name].Pattern; got != pattern {
			t.Errorf("%s pattern = %q, want %q", name, got, pattern)
		}
	}
	document, err := GenerateFromDescriptors(router.Descriptors(), []Component{component}, Info{
		Title:   "Patterns",
		Version: testVersion(),
	})
	if err != nil {
		t.Fatalf("GenerateFromDescriptors: %v", err)
	}
	operations := repairOperations(t, document)
	if got := operations["patterns.post"].Request[0].Schema; got.Kind != SchemaReference || got.Ref != component.Name {
		t.Fatalf("patterns.post request = %+v, want ref %q", got, component.Name)
	}
	data, err := document.JSON()
	if err != nil {
		t.Fatalf("JSON: %v", err)
	}
	if !strings.Contains(string(data), `\\d{5}`) {
		t.Fatalf("document JSON does not publish the digit pattern:\n%s", data)
	}
}

func TestPatternRejectsJavaScriptInvalidRepetition(t *testing.T) {
	invalid := []string{`^*a`, `$*`, `|*`, `(*`, `(?:*`, `^+a`, `$+`, `|?`, `(?:+`, `^{2}a`}
	for _, expr := range invalid {
		if safePattern(expr) {
			t.Errorf("safePattern(%q) = true, want false", expr)
		}
		if err := (Schema{Kind: SchemaString, Pattern: expr}).Validate(); err == nil {
			t.Errorf("Schema.Validate accepted %q", expr)
		}
	}
	valid := []string{`^\d{5}$`, `^a*?$`, `^(?:ab)+$`, `a|b*`, `(a)?`, `^[a-z]{2,3}$`, `^\w+$`, `^[\w-]+$`}
	for _, expr := range valid {
		if !safePattern(expr) {
			t.Errorf("safePattern(%q) = false, want true", expr)
		}
		if err := (Schema{Kind: SchemaString, Pattern: expr}).Validate(); err != nil {
			t.Errorf("Schema.Validate rejected %q: %v", expr, err)
		}
	}

	type invalidPatternRequest struct {
		AfterStart string `json:"afterStart"`
		AfterEnd   string `json:"afterEnd"`
	}
	router := httpx.NewRouter(httpx.Config{})
	router.Post[invalidPatternRequest, repairUser]("/invalid-patterns", func(context.Context, invalidPatternRequest) (repairUser, error) {
		return repairUser{}, nil
	}).Name("patterns.invalid")
	if err := router.Validate(); err != nil {
		t.Fatalf("router.Validate: %v", err)
	}
	var rules []validator.Metadata
	for _, rule := range []struct {
		path string
		expr string
	}{
		{"afterStart", `^*a`},
		{"afterEnd", `$*`},
	} {
		constraint, err := validator.Pattern(validator.FieldPath(rule.path), rule.expr)
		if err != nil {
			t.Fatalf("validator.Pattern(%q): %v", rule.path, err)
		}
		rules = append(rules, constraint.Metadata())
	}
	component, err := RequestComponent[invalidPatternRequest](rules...)
	if err != nil {
		t.Fatalf("RequestComponent: %v", err)
	}
	for _, property := range component.Schema.Properties {
		if property.Schema.Pattern != "" {
			t.Errorf("%s published invalid JSON Schema pattern %q", property.Name, property.Schema.Pattern)
		}
	}
	document, err := GenerateFromDescriptors(router.Descriptors(), []Component{component}, Info{
		Title:   "Invalid patterns",
		Version: testVersion(),
	})
	if err != nil {
		t.Fatalf("GenerateFromDescriptors: %v", err)
	}
	if _, err := document.JSON(); err != nil {
		t.Fatalf("JSON: %v", err)
	}
}
