package openapi

import (
	"errors"
	"math"
	"strings"
	"testing"
)

func TestSchemaKeywordValidation(t *testing.T) {
	valid := []Schema{
		{Kind: SchemaString, MinLength: new(0), MaxLength: new(10), Pattern: "^[a-z]+$"},
		{Kind: SchemaInteger, Minimum: new(float64(0)), Maximum: new(float64(10))},
		{Kind: SchemaNumber, Minimum: new(0.5)},
	}
	for i, schema := range valid {
		if err := schema.Validate(); err != nil {
			t.Errorf("valid[%d].Validate: %v", i, err)
		}
	}

	tests := []struct {
		name   string
		field  string
		schema Schema
	}{
		{"negative minLength", "minLength", Schema{Kind: SchemaString, MinLength: new(-1)}},
		{"inverted lengths", "maxLength", Schema{Kind: SchemaString, MinLength: new(5), MaxLength: new(2)}},
		{"invalid pattern", "pattern", Schema{Kind: SchemaString, Pattern: "("}},
		{"unsafe pattern", "pattern", Schema{Kind: SchemaString, Pattern: `a\sb`}},
		{"length on integer", "minLength", Schema{Kind: SchemaInteger, MinLength: new(1)}},
		{"pattern on integer", "pattern", Schema{Kind: SchemaInteger, Pattern: "^1$"}},
		{"range on string", "minimum", Schema{Kind: SchemaString, Minimum: new(float64(1))}},
		{"range on boolean", "maximum", Schema{Kind: SchemaBoolean, Maximum: new(float64(1))}},
		{"inverted minimum", "maximum", Schema{Kind: SchemaInteger, Minimum: new(float64(5)), Maximum: new(float64(2))}},
		{"NaN minimum", "minimum", Schema{Kind: SchemaNumber, Minimum: new(math.NaN())}},
		{"infinite maximum", "maximum", Schema{Kind: SchemaNumber, Maximum: new(math.Inf(1))}},
		{"pattern on reference", "pattern", Schema{Kind: SchemaReference, Ref: "User", Pattern: "^a$"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := test.schema.Validate()
			if err == nil {
				t.Fatal("Validate accepted an invalid schema")
			}
			if !errors.Is(err, ErrInvalid) {
				t.Fatalf("error = %v, want ErrInvalid", err)
			}
			if !strings.Contains(err.Error(), test.field) {
				t.Fatalf("error %q does not name %q", err, test.field)
			}
		})
	}
}

func TestSchemaKeywordsJSON(t *testing.T) {
	registry := Registry{
		Info: Info{Title: "Keywords", Version: testVersion()},
		Components: []Component{{
			Name: "Payload",
			Schema: Schema{
				Kind: SchemaObject,
				Properties: []Property{
					{Name: "name", Schema: Schema{Kind: SchemaString, MinLength: new(0), MaxLength: new(10), Pattern: "^[a-z]+$"}},
					{Name: "age", Schema: Schema{Kind: SchemaInteger, Minimum: new(float64(0)), Maximum: new(float64(120))}},
					{Name: "score", Schema: Schema{Kind: SchemaNumber, Minimum: new(0.5)}},
				},
				Required: []string{"name"},
			},
		}},
	}
	document := documentOf(t, registry)
	data, err := document.JSON()
	if err != nil {
		t.Fatalf("JSON: %v", err)
	}
	text := string(data)
	checks := []string{
		`"minLength": 0`,
		`"maxLength": 10`,
		`"pattern": "^[a-z]+$"`,
		`"minimum": 0`,
		`"maximum": 120`,
		`"minimum": 0.5`,
	}
	for _, check := range checks {
		if !strings.Contains(text, check) {
			t.Errorf("JSON does not contain %s:\n%s", check, text)
		}
	}
}

func keywordDocument(t *testing.T, schema Schema) Document {
	t.Helper()
	return documentOf(t, Registry{
		Info: Info{Title: "Keywords", Version: testVersion()},
		Operations: []Operation{{
			ID:      "widgets.create",
			Method:  MethodPost,
			Path:    "/widgets",
			Request: []MediaType{{Type: "application/json", Schema: schema}},
			Responses: []Response{{
				Status:      200,
				Description: "ok",
				Content:     []MediaType{{Type: "application/json", Schema: schema}},
			}},
		}},
	})
}

func TestValidateResponseSchemaKeywords(t *testing.T) {
	stringSchema := Schema{Kind: SchemaString, MinLength: new(2), MaxLength: new(4), Pattern: "^[a-zé]+$"}
	stringDocument := keywordDocument(t, stringSchema)
	if err := stringDocument.ValidateResponse("widgets.create", 200, []byte(`"éé"`)); err != nil {
		t.Fatalf("two code points should satisfy minLength 2 and maxLength 4: %v", err)
	}
	if err := stringDocument.ValidateResponse("widgets.create", 200, []byte(`"a"`)); err == nil {
		t.Fatal("minLength 2 accepted a one-character string")
	} else if !strings.Contains(err.Error(), "minLength") {
		t.Fatalf("error = %v, want minLength", err)
	}
	if err := stringDocument.ValidateResponse("widgets.create", 200, []byte(`"abcde"`)); err == nil {
		t.Fatal("maxLength 4 accepted a five-character string")
	} else if !strings.Contains(err.Error(), "maxLength") {
		t.Fatalf("error = %v, want maxLength", err)
	}
	if err := stringDocument.ValidateResponse("widgets.create", 200, []byte(`"1234"`)); err == nil {
		t.Fatal("pattern accepted digits")
	} else if !strings.Contains(err.Error(), "pattern") {
		t.Fatalf("error = %v, want pattern", err)
	}

	integerSchema := Schema{Kind: SchemaInteger, Minimum: new(float64(0)), Maximum: new(float64(10))}
	integerDocument := keywordDocument(t, integerSchema)
	if err := integerDocument.ValidateResponse("widgets.create", 200, []byte(`0`)); err != nil {
		t.Fatalf("minimum 0 rejected 0: %v", err)
	}
	if err := integerDocument.ValidateResponse("widgets.create", 200, []byte(`-1`)); err == nil {
		t.Fatal("minimum 0 accepted -1")
	} else if !strings.Contains(err.Error(), "minimum") {
		t.Fatalf("error = %v, want minimum", err)
	}
	if err := integerDocument.ValidateResponse("widgets.create", 200, []byte(`11`)); err == nil {
		t.Fatal("maximum 10 accepted 11")
	} else if !strings.Contains(err.Error(), "maximum") {
		t.Fatalf("error = %v, want maximum", err)
	}

	numberSchema := Schema{Kind: SchemaNumber, Minimum: new(0.5)}
	numberDocument := keywordDocument(t, numberSchema)
	if err := numberDocument.ValidateResponse("widgets.create", 200, []byte(`0.25`)); err == nil {
		t.Fatal("minimum 0.5 accepted 0.25")
	}
	if err := numberDocument.ValidateResponse("widgets.create", 200, []byte(`0.5`)); err != nil {
		t.Fatalf("minimum 0.5 rejected 0.5: %v", err)
	}
}

func keywordOperation(request, response Schema) Registry {
	return Registry{
		Info: Info{Title: "Keywords", Version: testVersion()},
		Operations: []Operation{{
			ID:      "widgets.create",
			Method:  MethodPost,
			Path:    "/widgets",
			Request: []MediaType{{Type: "application/json", Schema: request}},
			Responses: []Response{{
				Status:      200,
				Description: "ok",
				Content:     []MediaType{{Type: "application/json", Schema: response}},
			}},
		}},
	}
}

func TestDiffSchemaKeywordDirection(t *testing.T) {
	tests := []struct {
		name     string
		path     string
		old      Schema
		next     Schema
		request  Compatibility
		response Compatibility
	}{
		{
			name:     "minLength raised",
			old:      Schema{Kind: SchemaString, MinLength: new(2)},
			next:     Schema{Kind: SchemaString, MinLength: new(4)},
			request:  Breaking,
			response: Compatible,
			path:     ".minLength",
		},
		{
			name:     "minLength lowered",
			old:      Schema{Kind: SchemaString, MinLength: new(4)},
			next:     Schema{Kind: SchemaString, MinLength: new(2)},
			request:  Compatible,
			response: Breaking,
			path:     ".minLength",
		},
		{
			name:     "maxLength lowered",
			old:      Schema{Kind: SchemaString, MaxLength: new(10)},
			next:     Schema{Kind: SchemaString, MaxLength: new(5)},
			request:  Breaking,
			response: Compatible,
			path:     ".maxLength",
		},
		{
			name:     "maxLength raised",
			old:      Schema{Kind: SchemaString, MaxLength: new(5)},
			next:     Schema{Kind: SchemaString, MaxLength: new(10)},
			request:  Compatible,
			response: Breaking,
			path:     ".maxLength",
		},
		{
			name:     "minimum raised",
			old:      Schema{Kind: SchemaInteger, Minimum: new(float64(0))},
			next:     Schema{Kind: SchemaInteger, Minimum: new(float64(5))},
			request:  Breaking,
			response: Compatible,
			path:     ".minimum",
		},
		{
			name:     "minimum lowered",
			old:      Schema{Kind: SchemaInteger, Minimum: new(float64(5))},
			next:     Schema{Kind: SchemaInteger, Minimum: new(float64(0))},
			request:  Compatible,
			response: Breaking,
			path:     ".minimum",
		},
		{
			name:     "maximum lowered",
			old:      Schema{Kind: SchemaNumber, Maximum: new(float64(10))},
			next:     Schema{Kind: SchemaNumber, Maximum: new(float64(5))},
			request:  Breaking,
			response: Compatible,
			path:     ".maximum",
		},
		{
			name:     "maximum raised",
			old:      Schema{Kind: SchemaNumber, Maximum: new(float64(5))},
			next:     Schema{Kind: SchemaNumber, Maximum: new(float64(10))},
			request:  Compatible,
			response: Breaking,
			path:     ".maximum",
		},
		{
			name:     "pattern added",
			old:      Schema{Kind: SchemaString},
			next:     Schema{Kind: SchemaString, Pattern: "^[a-z]+$"},
			request:  Breaking,
			response: Compatible,
			path:     ".pattern",
		},
		{
			name:     "pattern removed",
			old:      Schema{Kind: SchemaString, Pattern: "^[a-z]+$"},
			next:     Schema{Kind: SchemaString},
			request:  Compatible,
			response: Breaking,
			path:     ".pattern",
		},
		{
			name:     "pattern changed",
			old:      Schema{Kind: SchemaString, Pattern: "^[a-z]+$"},
			next:     Schema{Kind: SchemaString, Pattern: "^[a-z0-9]+$"},
			request:  Breaking,
			response: Breaking,
			path:     ".pattern",
		},
		{
			name:     "minimum removed",
			old:      Schema{Kind: SchemaInteger, Minimum: new(float64(1))},
			next:     Schema{Kind: SchemaInteger},
			request:  Compatible,
			response: Breaking,
			path:     ".minimum",
		},
		{
			name:     "maximum removed",
			old:      Schema{Kind: SchemaInteger, Maximum: new(float64(1))},
			next:     Schema{Kind: SchemaInteger},
			request:  Compatible,
			response: Breaking,
			path:     ".maximum",
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			oldDocument := documentOf(t, keywordOperation(test.old, test.old))
			nextDocument := documentOf(t, keywordOperation(test.next, test.next))

			report, err := Diff(oldDocument, nextDocument)
			if err != nil {
				t.Fatalf("Diff: %v", err)
			}
			requestPath := "requestBody.application/json.schema" + test.path
			responsePath := "responses.200.content.application/json.schema" + test.path
			if !hasChange(report.Changes, test.request, requestPath) {
				t.Errorf("request: no %v change at %q; changes: %+v", test.request, requestPath, report.Changes)
			}
			if !hasChange(report.Changes, test.response, responsePath) {
				t.Errorf("response: no %v change at %q; changes: %+v", test.response, responsePath, report.Changes)
			}
		})
	}
}

func TestSafePattern(t *testing.T) {
	safe := []string{
		`^[a-z]+$`,
		`^[A-Za-z0-9_.-]+$`,
		`^[^@]+@[^@]+\.[^@]+$`,
		`^(cat|dog)$`,
		`^[0-9]{3}-[0-9]{4}$`,
		`^a{2,}$`,
		`(?:ab|cd)*`,
		`^\d{5}$`,
		`^\D+$`,
		`^\w+$`,
		`^\W+$`,
		`^[\w-]+$`,
	}
	for _, pattern := range safe {
		if !safePattern(pattern) {
			t.Errorf("safePattern(%q) = false, want true", pattern)
		}
	}
	unsafe := []string{
		`^[^@\s]+@[^@\s]+\.[^@\s]+$`,
		`^\bword\b$`,
		`a.b`,
		`\p{L}+`,
		`(?i)abc`,
		`(?P<name>a)`,
		`[[:alpha:]]`,
		`(a)\1`,
		`[a-\d]`,
		`\u0041`,
		``,
	}
	for _, pattern := range unsafe {
		if safePattern(pattern) {
			t.Errorf("safePattern(%q) = true, want false", pattern)
		}
	}
}
