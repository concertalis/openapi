package openapi

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	httpx "github.com/concertalis/http"
	"github.com/concertalis/validator"
)

type componentAddress struct { //nolint:govet // declaration order is the JSON order under test
	City string  `json:"city"`
	Zip  *string `json:"zip,omitempty"`
}

type componentInner struct { //nolint:govet // declaration order is the JSON order under test
	ID   int    `json:"id"`
	Note string `json:"note,omitempty"`
}

type componentText struct{}

func (componentText) MarshalText() ([]byte, error) { return []byte("shown"), nil }

type componentJSON struct{ N int }

func (componentJSON) MarshalJSON() ([]byte, error) { return []byte(`{"custom":true}`), nil }

type componentPtrJSON struct{ N int }

func (*componentPtrJSON) MarshalJSON() ([]byte, error) { return []byte(`"pointer"`), nil }

type componentPayload struct { //nolint:govet // declaration order is the JSON order under test
	Name    string           `json:"name"`
	Ignored string           `json:"-"`
	Empty   string           `json:"empty,omitempty"`
	Zero    string           `json:"zero,omitzero"`
	Count   int              `json:"count,string"`
	Flag    bool             `json:"flag,string"`
	Rate    float64          `json:"rate,string"`
	Ptr     *int             `json:"ptr"`
	PtrOmit *int             `json:"ptrOmit,omitempty"`
	Bytes   []byte           `json:"bytes"`
	Tags    []string         `json:"tags"`
	Labels  map[string]int   `json:"labels"`
	When    time.Time        `json:"when"`
	Text    componentText    `json:"text"`
	Custom  componentJSON    `json:"custom"`
	Address componentAddress `json:"address"`
	componentInner
	hidden string
}

func (p componentPayload) hiddenValue() string { return p.hidden }

type componentEmbedA struct {
	X string `json:"x"`
}

type componentEmbedB struct {
	Y int `json:"y"`
}

type componentEmbedOuter struct {
	componentEmbedA
	componentEmbedB
	Z bool `json:"z"`
}

type componentPtrInner struct {
	P string `json:"p"`
}

type componentPtrOuter struct {
	*componentPtrInner
	Q string `json:"q"`
}

type componentTaggedInner struct {
	A int `json:"a"`
}

type componentTaggedOuter struct {
	componentTaggedInner `json:"inner"`
}

type componentRecursive struct {
	Name     string               `json:"name"`
	Next     *componentRecursive  `json:"next,omitempty"`
	Children []componentRecursive `json:"children,omitempty"`
}

func TestResponseComponentShapeFromGoType(t *testing.T) {
	if got := (componentPayload{hidden: "secret"}).hiddenValue(); got != "secret" {
		t.Fatalf("hiddenValue = %q", got)
	}
	component, err := ResponseComponent[componentPayload]()
	if err != nil {
		t.Fatalf("ResponseComponent: %v", err)
	}
	if want := reflect.TypeFor[componentPayload]().String(); component.Name != want {
		t.Fatalf("Name = %q, want %q", component.Name, want)
	}
	if component.Schema.Kind != SchemaObject {
		t.Fatalf("Kind = %v, want object", component.Schema.Kind)
	}
	var names []string
	for _, property := range component.Schema.Properties {
		names = append(names, property.Name)
	}
	wantNames := []string{
		"name", "empty", "zero", "count", "flag", "rate", "ptr", "ptrOmit",
		"bytes", "tags", "labels", "when", "text", "custom", "address", "id", "note",
	}
	if !reflect.DeepEqual(names, wantNames) {
		t.Fatalf("property order = %v, want %v", names, wantNames)
	}
	wantRequired := map[string]bool{
		"name": true, "empty": false, "zero": false, "count": true, "flag": true,
		"rate": true, "ptr": true, "ptrOmit": false, "bytes": true, "tags": true,
		"labels": true, "when": true, "text": true, "custom": true, "address": true,
		"id": true, "note": false,
	}
	required := make(map[string]bool, len(component.Schema.Required))
	for _, name := range component.Schema.Required {
		required[name] = true
	}
	for name, want := range wantRequired {
		if required[name] != want {
			t.Errorf("required[%q] = %v, want %v (required: %v)", name, required[name], want, component.Schema.Required)
		}
	}

	prop := func(name string) Schema {
		t.Helper()
		for _, property := range component.Schema.Properties {
			if property.Name == name {
				return property.Schema
			}
		}
		t.Fatalf("property %q missing", name)
		return Schema{}
	}
	if prop("name").Kind != SchemaString || prop("name").Nullable {
		t.Errorf("name schema = %+v", prop("name"))
	}
	for _, absent := range []string{"ignored", "Ignored", "hidden"} {
		for _, name := range names {
			if name == absent {
				t.Errorf("ignored or unexported field %q leaked into the component", absent)
			}
		}
	}
	if prop("count").Kind != SchemaString || prop("flag").Kind != SchemaString || prop("rate").Kind != SchemaString {
		t.Errorf("string-tagged fields = count:%+v flag:%+v rate:%+v", prop("count"), prop("flag"), prop("rate"))
	}
	if prop("ptr").Kind != SchemaInteger || !prop("ptr").Nullable {
		t.Errorf("ptr schema = %+v, want nullable integer", prop("ptr"))
	}
	if prop("bytes").Kind != SchemaString || prop("bytes").Format != "byte" || !prop("bytes").Nullable {
		t.Errorf("bytes schema = %+v, want nullable base64 string", prop("bytes"))
	}
	if prop("tags").Kind != SchemaArray || prop("tags").Items == nil || prop("tags").Items.Kind != SchemaString || !prop("tags").Nullable {
		t.Errorf("tags schema = %+v, want nullable array of string", prop("tags"))
	}
	if prop("labels").Kind != SchemaUnknown {
		t.Errorf("labels schema = %+v, want unknown", prop("labels"))
	}
	if prop("when").Kind != SchemaString || prop("when").Format != "date-time" {
		t.Errorf("when schema = %+v, want date-time string", prop("when"))
	}
	if prop("text").Kind != SchemaString {
		t.Errorf("text schema = %+v, want string", prop("text"))
	}
	if prop("custom").Kind != SchemaUnknown {
		t.Errorf("custom schema = %+v, want unknown", prop("custom"))
	}
	address := prop("address")
	if address.Kind != SchemaObject || len(address.Properties) != 2 {
		t.Fatalf("address schema = %+v", address)
	}
	if address.Properties[0].Name != "city" || address.Properties[0].Schema.Nullable || len(address.Required) != 1 || address.Required[0] != "city" {
		t.Errorf("address city schema = %+v, required %v", address.Properties[0], address.Required)
	}
	zip := address.Properties[1]
	if zip.Name != "zip" || zip.Schema.Kind != SchemaString || !zip.Schema.Nullable {
		t.Errorf("address zip schema = %+v", zip)
	}
	if err := component.Validate(); err != nil {
		t.Fatalf("component.Validate: %v", err)
	}

	// Every real encoded value of the type must satisfy the generated schema.
	five := 5
	full := componentPayload{
		Name:    "ada",
		Count:   42,
		Flag:    true,
		Rate:    1.5,
		Ptr:     &five,
		Bytes:   []byte("hi"),
		Tags:    []string{"a"},
		Labels:  map[string]int{"a": 1},
		When:    time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC),
		Text:    componentText{},
		Custom:  componentJSON{N: 1},
		Address: componentAddress{City: "Paris", Zip: new("75001")},
		ID:      1,
		Note:    "n",
	}
	values := []componentPayload{{}, full}
	document := documentOf(t, Registry{
		Info:       Info{Title: "Payload", Version: testVersion()},
		Components: []Component{component},
		Operations: []Operation{{
			ID:     "payload.get",
			Method: MethodGet,
			Path:   "/payload",
			Responses: []Response{{
				Status:      200,
				Description: "ok",
				Content:     []MediaType{{Type: "application/json", Schema: ref(component.Name)}},
			}},
		}},
	})
	for i, value := range values {
		encoded, err := json.Marshal(value)
		if err != nil {
			t.Fatalf("json.Marshal value %d: %v", i, err)
		}
		if err := document.ValidateResponse("payload.get", 200, encoded); err != nil {
			t.Errorf("ValidateResponse on encoded value %d failed: %v\n%s", i, err, encoded)
		}
	}
}

func TestComponentEmbeddedFieldsAndConflicts(t *testing.T) {
	outer, err := ResponseComponent[componentEmbedOuter]()
	if err != nil {
		t.Fatalf("ResponseComponent: %v", err)
	}
	var names []string
	for _, property := range outer.Schema.Properties {
		names = append(names, property.Name)
	}
	if !reflect.DeepEqual(names, []string{"x", "y", "z"}) {
		t.Fatalf("properties = %v, want [x y z]", names)
	}
	outerValue := componentEmbedOuter{X: "x", Y: 1, Z: true}
	encoded, err := json.Marshal(outerValue)
	if err != nil {
		t.Fatalf("json.Marshal outer: %v", err)
	}
	if !strings.Contains(string(encoded), `"x":"x"`) {
		t.Fatalf("encoding/json flattened fields differently: %s", encoded)
	}
	if err = outer.Validate(); err != nil {
		t.Fatalf("embedded component invalid: %v", err)
	}

	tagged, err := ResponseComponent[componentTaggedOuter]()
	if err != nil {
		t.Fatalf("ResponseComponent tagged: %v", err)
	}
	if len(tagged.Schema.Properties) != 1 || tagged.Schema.Properties[0].Name != "inner" ||
		tagged.Schema.Properties[0].Schema.Kind != SchemaObject {
		t.Fatalf("tagged embedded schema = %+v, want named object inner", tagged.Schema)
	}

	pointerOuter, err := ResponseComponent[componentPtrOuter]()
	if err != nil {
		t.Fatalf("ResponseComponent pointer embedded: %v", err)
	}
	for _, name := range pointerOuter.Schema.Required {
		if name == "p" {
			t.Fatalf("promoted field through nil-able embedded pointer marked required: %+v", pointerOuter.Schema)
		}
	}
	if !slices.Contains(pointerOuter.Schema.Required, "q") {
		t.Fatalf("q should be required: %+v", pointerOuter.Schema.Required)
	}
	document := documentOf(t, Registry{
		Info:       Info{Title: "Embedded", Version: testVersion()},
		Components: []Component{pointerOuter},
		Operations: []Operation{{
			ID: "embedded.get", Method: MethodGet, Path: "/embedded",
			Responses: []Response{{Status: 200, Description: "ok", Content: []MediaType{{Type: "application/json", Schema: ref(pointerOuter.Name)}}}},
		}},
	})
	withInner := componentPtrOuter{&componentPtrInner{P: "p"}, "q"}
	for _, value := range []componentPtrOuter{{Q: "q"}, withInner} {
		encoded, err := json.Marshal(value)
		if err != nil {
			t.Fatalf("json.Marshal: %v", err)
		}
		if err := document.ValidateResponse("embedded.get", 200, encoded); err != nil {
			t.Errorf("ValidateResponse failed for %s: %v", encoded, err)
		}
	}
}

func TestComponentCustomMarshalersAndPointers(t *testing.T) {
	type inner struct { //nolint:govet // declaration order is the JSON order under test
		Value  componentPtrJSON  `json:"value"`
		Ptr    *componentPtrJSON `json:"ptr"`
		Number json.Number       `json:"number"`
	}
	component, err := ResponseComponent[inner]()
	if err != nil {
		t.Fatalf("ResponseComponent: %v", err)
	}
	valueProp := component.Schema.Properties[0].Schema
	if valueProp.Kind != SchemaObject {
		t.Errorf("value field with pointer-receiver MarshalJSON = %+v, want underlying object", valueProp)
	}
	ptrProp := component.Schema.Properties[1].Schema
	if ptrProp.Kind != SchemaUnknown {
		t.Errorf("pointer field with MarshalJSON = %+v, want unknown", ptrProp)
	}
	numberProp := component.Schema.Properties[2].Schema
	if numberProp.Kind != SchemaNumber {
		t.Errorf("json.Number schema = %+v, want number", numberProp)
	}
	encoded, err := json.Marshal(inner{Value: componentPtrJSON{N: 1}, Ptr: &componentPtrJSON{N: 2}, Number: json.Number("1.5")})
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}
	if err := checkValue(Document{}, component.Schema, mustDecodeJSON(t, encoded), "body", 0); err != nil {
		t.Errorf("encoded value does not match schema: %v (%s)", err, encoded)
	}
}

func mustDecodeJSON(t *testing.T, data []byte) any {
	t.Helper()
	var value any
	if err := json.Unmarshal(data, &value); err != nil {
		t.Fatalf("json.Unmarshal: %v", err)
	}
	return value
}

func TestComponentRecursiveTypeTerminates(t *testing.T) {
	component, err := ResponseComponent[componentRecursive]()
	if err != nil {
		t.Fatalf("ResponseComponent: %v", err)
	}
	if err := component.Validate(); err != nil {
		t.Fatalf("recursive component invalid: %v", err)
	}
	next := component.Schema.Properties[1].Schema
	if next.Kind != SchemaUnknown {
		t.Fatalf("recursive field schema = %+v, want unknown", next)
	}
	children := component.Schema.Properties[2].Schema
	if children.Kind != SchemaArray || children.Items == nil || children.Items.Kind != SchemaUnknown {
		t.Fatalf("recursive slice schema = %+v, want array of unknown", children)
	}
	document := documentOf(t, Registry{
		Info:       Info{Title: "Recursive", Version: testVersion()},
		Components: []Component{component},
	})
	if _, err := document.JSON(); err != nil {
		t.Fatalf("JSON: %v", err)
	}
}

func createUserMetadata(t *testing.T) []validator.Metadata {
	t.Helper()
	emailPattern, err := validator.Pattern("email", `^[^@\s]+@[^@\s]+\.[^@\s]+$`)
	if err != nil {
		t.Fatalf("Pattern email: %v", err)
	}
	namePattern, err := validator.Pattern("name", `^[a-z]+$`)
	if err != nil {
		t.Fatalf("Pattern name: %v", err)
	}
	customRule := validator.New("name", "even", func(string) error { return nil })
	return []validator.Metadata{
		validator.Required[string]("name").Metadata(),
		validator.Length[string]("name", 1, 100).Metadata(),
		namePattern.Metadata(),
		validator.Required[string]("email").Metadata(),
		validator.Length[string]("email", 3, 254).Metadata(),
		emailPattern.Metadata(),
		validator.Range[int]("age", 18, 120).Metadata(),
		validator.Required[*string]("nickname").Metadata(),
		validator.Required[[]string]("tags").Metadata(),
		validator.Enum[string]("role", "admin", "member").Metadata(),
		validator.Range[float64]("score", 0.5, 10.5).Metadata(),
		validator.Length[string]("note", 0, 10).In("default", "update").Metadata(),
		customRule.Metadata(),
		validator.Length[string]("age", 1, 2).In("update").Metadata(),
		validator.Range[string]("name", "a", "z").Metadata(),
	}
}

type createUserRequest struct { //nolint:govet // declaration order is the JSON order under test
	Name     string   `json:"name"`
	Email    string   `json:"email"`
	Age      int      `json:"age"`
	Nickname *string  `json:"nickname,omitempty"`
	Tags     []string `json:"tags,omitempty"`
	Role     string   `json:"role"`
	Score    float64  `json:"score"`
	Note     string   `json:"note"`
}

func TestRequestComponentAppliesValidatorRules(t *testing.T) {
	component, err := RequestComponent[createUserRequest](createUserMetadata(t)...)
	if err != nil {
		t.Fatalf("RequestComponent: %v", err)
	}
	if err := component.Validate(); err != nil {
		t.Fatalf("component.Validate: %v", err)
	}
	if want := reflect.TypeFor[createUserRequest]().String(); component.Name != want {
		t.Fatalf("Name = %q, want %q", component.Name, want)
	}
	props := make(map[string]Schema)
	for _, property := range component.Schema.Properties {
		props[property.Name] = property.Schema
	}
	required := make(map[string]bool)
	for _, name := range component.Schema.Required {
		required[name] = true
	}
	for _, name := range []string{"name", "email", "nickname", "tags"} {
		if !required[name] {
			t.Errorf("required[%q] = false, want true (required: %v)", name, component.Schema.Required)
		}
	}
	for _, name := range []string{"age", "role", "score", "note"} {
		if required[name] {
			t.Errorf("required[%q] = true, want false", name)
		}
	}

	name := props["name"]
	if name.MinLength == nil || *name.MinLength != 1 || name.MaxLength == nil || *name.MaxLength != 100 {
		t.Errorf("name bounds = %v..%v, want 1..100", name.MinLength, name.MaxLength)
	}
	if name.Pattern != `^[a-z]+$` {
		t.Errorf("name pattern = %q, want safe pattern", name.Pattern)
	}
	if name.Nullable {
		t.Error("required name is marked nullable")
	}

	email := props["email"]
	if email.MinLength == nil || *email.MinLength != 3 || email.MaxLength == nil || *email.MaxLength != 254 {
		t.Errorf("email bounds = %v..%v, want 3..254", email.MinLength, email.MaxLength)
	}
	if email.Pattern != "" {
		t.Errorf("unsafe email pattern was published: %q", email.Pattern)
	}

	age := props["age"]
	if age.Minimum == nil || *age.Minimum != 18 || age.Maximum == nil || *age.Maximum != 120 {
		t.Errorf("age bounds = %v..%v, want 18..120", age.Minimum, age.Maximum)
	}
	score := props["score"]
	if score.Minimum == nil || *score.Minimum != 0.5 || score.Maximum == nil || *score.Maximum != 10.5 {
		t.Errorf("score bounds = %v..%v, want 0.5..10.5", score.Minimum, score.Maximum)
	}
	nickname := props["nickname"]
	if nickname.Nullable {
		t.Error("Required rejects null, so required nickname must not be nullable")
	}
	tags := props["tags"]
	if tags.Nullable {
		t.Error("Required rejects null, so required tags must not be nullable")
	}
	if props["role"].Kind != SchemaString || !reflect.DeepEqual(props["role"].Enum, []string{"admin", "member"}) {
		t.Errorf("role enum = %+v", props["role"].Enum)
	}
	note := props["note"]
	if note.MinLength == nil || *note.MinLength != 0 || note.MaxLength == nil || *note.MaxLength != 10 {
		t.Errorf("default-group note bounds = %v..%v, want 0..10", note.MinLength, note.MaxLength)
	}
	if props["age"].MinLength != nil {
		t.Error("non-default group rule leaked into the default schema")
	}
	if name.MinLength != nil && *name.MinLength == 1 {
		// The Range[string] rule is runtime-only and the custom rule carries no
		// keyword; neither replaces the Length rule above.
		t.Log("runtime-only rules left out as expected")
	}
}

func TestRequestComponentNestedRulesAndMissingField(t *testing.T) {
	type address struct {
		City string `json:"city"`
	}
	type request struct {
		Address address `json:"address"`
	}
	rules := []validator.Metadata{
		validator.Required[string]("address.city").Metadata(),
		validator.Length[string]("address.city", 2, 20).Metadata(),
	}
	component, err := RequestComponent[request](rules...)
	if err != nil {
		t.Fatalf("RequestComponent: %v", err)
	}
	addr := component.Schema.Properties[0].Schema
	if len(addr.Required) != 1 || addr.Required[0] != "city" {
		t.Fatalf("nested required = %v, want [city]", addr.Required)
	}
	city := addr.Properties[0].Schema
	if city.MinLength == nil || *city.MinLength != 2 || city.MaxLength == nil || *city.MaxLength != 20 {
		t.Fatalf("nested bounds = %v..%v", city.MinLength, city.MaxLength)
	}

	_, err = RequestComponent[request](validator.Required[string]("missing").Metadata())
	if !errors.Is(err, ErrInvalid) {
		t.Fatalf("missing field error = %v, want ErrInvalid", err)
	}
	if !strings.Contains(err.Error(), "missing") {
		t.Fatalf("missing field error %q should name the field", err)
	}
}

func TestRequestComponentExcludesNonBodySources(t *testing.T) {
	type mixed struct { //nolint:govet // declaration order is the JSON order under test
		ID     string         `path:"id"`
		Search string         `query:"search"`
		Auth   string         `header:"Authorization"`
		File   httpx.Upload   `multipart:"file"`
		Files  []httpx.Upload `multipart:"files"`
		Name   string         `json:"name"`
	}
	component, err := RequestComponent[mixed]()
	if err != nil {
		t.Fatalf("RequestComponent: %v", err)
	}
	if len(component.Schema.Properties) != 1 || component.Schema.Properties[0].Name != "name" {
		t.Fatalf("body properties = %+v, want only name", component.Schema.Properties)
	}
}

type routerRequest struct {
	ID    string `path:"id"`
	Name  string `json:"name"`
	Email string `json:"email"`
}

type routerResponse struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

func TestRequestAndResponseComponentsMatchRouterDTOs(t *testing.T) {
	router := httpx.NewRouter(httpx.Config{})
	router.Post[routerRequest, routerResponse]("/users", func(context.Context, routerRequest) (routerResponse, error) {
		return routerResponse{}, nil
	}).Name("users.create")
	if err := router.Validate(); err != nil {
		t.Fatalf("router.Validate: %v", err)
	}
	descriptors := router.Descriptors()
	if len(descriptors) != 1 {
		t.Fatalf("descriptors = %d, want 1", len(descriptors))
	}
	rules := []validator.Metadata{
		validator.Required[string]("name").Metadata(),
		validator.Length[string]("name", 2, 50).Metadata(),
	}
	request, err := RequestComponent[routerRequest](rules...)
	if err != nil {
		t.Fatalf("RequestComponent: %v", err)
	}
	response, err := ResponseComponent[routerResponse]()
	if err != nil {
		t.Fatalf("ResponseComponent: %v", err)
	}
	if request.Name != descriptors[0].Request.DTO {
		t.Fatalf("request component Name = %q, descriptor DTO = %q", request.Name, descriptors[0].Request.DTO)
	}
	if response.Name != descriptors[0].Response.DTO {
		t.Fatalf("response component Name = %q, descriptor DTO = %q", response.Name, descriptors[0].Response.DTO)
	}
	document, err := GenerateFromDescriptors(descriptors, []Component{request, response}, Info{
		Title:   "Router components",
		Version: testVersion(),
	})
	if err != nil {
		t.Fatalf("GenerateFromDescriptors: %v", err)
	}
	operation := document.Operations[0]
	if len(operation.Request) != 1 || operation.Request[0].Schema.Ref != request.Name {
		t.Fatalf("request schema = %+v, want ref %q", operation.Request, request.Name)
	}
	if got := operation.Responses[0].Content[0].Schema.Ref; got != response.Name {
		t.Fatalf("response schema ref = %q, want %q", got, response.Name)
	}
	data, err := document.JSON()
	if err != nil {
		t.Fatalf("JSON: %v", err)
	}
	if !strings.Contains(string(data), `"minLength": 2`) || !strings.Contains(string(data), `"maxLength": 50`) {
		t.Fatalf("document JSON lacks name length rules:\n%s", data)
	}
	if err := document.ValidateResponse("users.create", 200, []byte(`{"id":"1","name":"ada"}`)); err != nil {
		t.Fatalf("ValidateResponse: %v", err)
	}
}
