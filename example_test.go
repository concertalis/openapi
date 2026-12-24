package openapi_test

import (
	"context"
	"errors"
	"fmt"

	httpx "github.com/concertalis/http"
	"github.com/concertalis/openapi"
	"github.com/concertalis/validator"
)

// usersRegistry is the small input the examples share: one operation that lists
// users and one named schema it references.
func usersRegistry() openapi.Registry {
	return openapi.Registry{
		Info: openapi.Info{
			Title:   "Users",
			Version: openapi.SchemaVersion{Major: 1},
		},
		Operations: []openapi.Operation{{
			ID:      "users.list",
			Method:  openapi.MethodGet,
			Path:    "/users",
			Summary: "List users",
			Responses: []openapi.Response{{
				Status:      200,
				Description: "The users",
				Content: []openapi.MediaType{{
					Type:   "application/json",
					Schema: openapi.Schema{Kind: openapi.SchemaArray, Items: &openapi.Schema{Kind: openapi.SchemaString}},
				}},
			}},
		}},
	}
}

// ExampleGenerate generates a document from a registry the caller already
// holds. Generate validates the registry, freezes it and publishes 3.1.0.
func ExampleGenerate() {
	document, err := openapi.Generate(usersRegistry())
	if err != nil {
		fmt.Println("generate:", err)
		return
	}
	fmt.Println(document.OpenAPI)
	fmt.Println(document.Operations[0].ID)
	// Output:
	// 3.1.0
	// users.list
}

// ExampleGenerateFromDescriptors projects http route descriptors and generates
// the document in one call. A {name} segment becomes a required path parameter.
func ExampleGenerateFromDescriptors() {
	descriptors := []httpx.RouteDescriptor{{
		Name:    "users.show",
		Method:  "GET",
		Pattern: "/users/{id}",
	}}
	info := openapi.Info{Title: "Users", Version: openapi.SchemaVersion{Major: 1}}
	document, err := openapi.GenerateFromDescriptors(descriptors, nil, info)
	if err != nil {
		fmt.Println("generate:", err)
		return
	}
	parameter := document.Operations[0].Parameters[0]
	fmt.Println(document.Operations[0].ID)
	fmt.Printf("%s in=%s required=%t\n", parameter.Name, parameter.In, parameter.Required)
	// Output:
	// users.show
	// id in=path required=true
}

// ExampleDiff compares two documents and reports every change with a verdict.
func ExampleDiff() {
	old, err := openapi.Generate(usersRegistry())
	if err != nil {
		fmt.Println("generate:", err)
		return
	}
	// A document with no operations removes the GET /users route.
	next, err := openapi.Generate(openapi.Registry{Info: old.Info})
	if err != nil {
		fmt.Println("generate:", err)
		return
	}

	report, err := openapi.Diff(old, next)
	if err != nil {
		fmt.Println("diff:", err)
		return
	}
	fmt.Println(report.IsCompatible())
	fmt.Println(report.Breaking()[0].Path)
	fmt.Println(errors.Is(report.Err(), openapi.ErrIncompatible))
	// Output:
	// false
	// paths./users.get
	// true
}

// ExampleDocument_JSON renders the document as stable, ordered OpenAPI JSON.
// The same document produces the same bytes on every run.
func ExampleDocument_JSON() {
	document, err := openapi.Generate(usersRegistry())
	if err != nil {
		fmt.Println("generate:", err)
		return
	}
	data, err := document.JSON()
	if err != nil {
		fmt.Println("render:", err)
		return
	}
	fmt.Println(string(data))
	// Output:
	// {
	//   "openapi": "3.1.0",
	//   "info": {
	//     "title": "Users",
	//     "version": "1.0.0"
	//   },
	//   "paths": {
	//     "/users": {
	//       "get": {
	//         "operationId": "users.list",
	//         "summary": "List users",
	//         "responses": {
	//           "200": {
	//             "description": "The users",
	//             "content": {
	//               "application/json": {
	//                 "schema": {
	//                   "type": "array",
	//                   "items": {
	//                     "type": "string"
	//                   }
	//                 }
	//               }
	//             }
	//           }
	//         }
	//       }
	//     }
	//   },
	//   "components": {
	//     "schemas": {}
	//   }
	// }
}

// createUserExample is the request DTO the component example describes.
type createUserExample struct {
	Name  string `json:"name"`
	Email string `json:"email"`
}

type createUserExampleFields struct {
	Name  validator.Field[string]
	Email validator.Field[string]
}

// ExampleRequestComponent builds a request component from one Go type and one
// validator schema, then publishes a document from a real router that uses the
// same type. The rule bounds and pattern reach the OpenAPI schema without a
// second handwritten Component.
func ExampleRequestComponent() {
	schema := validator.NewSchema[createUserExampleFields]("create_user")
	namePattern, err := validator.Pattern("name", `^[a-z]+$`)
	if err != nil {
		fmt.Println("pattern:", err)
		return
	}
	nameAccessor := func(f createUserExampleFields) validator.Field[string] { return f.Name }
	emailAccessor := func(f createUserExampleFields) validator.Field[string] { return f.Email }
	if err = schema.Add(
		validator.Bind(validator.Required[string]("name"), nameAccessor),
		validator.Bind(validator.Length[string]("name", 2, 50), nameAccessor),
		validator.Bind(namePattern, nameAccessor),
		validator.Bind(validator.Required[string]("email"), emailAccessor),
	); err != nil {
		fmt.Println("schema:", err)
		return
	}
	component, err := openapi.RequestComponent[createUserExample](schema.Metadata()...)
	if err != nil {
		fmt.Println("component:", err)
		return
	}
	router := httpx.NewRouter(httpx.Config{})
	router.Post[createUserExample, struct{}]("/users", func(context.Context, createUserExample) (struct{}, error) {
		return struct{}{}, nil
	}).Name("users.create")
	document, err := openapi.GenerateFromDescriptors(router.Descriptors(), []openapi.Component{component}, openapi.Info{
		Title:   "Users",
		Version: openapi.SchemaVersion{Major: 1},
	})
	if err != nil {
		fmt.Println("generate:", err)
		return
	}
	data, err := document.JSON()
	if err != nil {
		fmt.Println("json:", err)
		return
	}
	fmt.Println(string(data))
	// Output:
	// {
	//   "openapi": "3.1.0",
	//   "info": {
	//     "title": "Users",
	//     "version": "1.0.0"
	//   },
	//   "paths": {
	//     "/users": {
	//       "post": {
	//         "operationId": "users.create",
	//         "summary": "users.create",
	//         "requestBody": {
	//           "required": true,
	//           "content": {
	//             "application/json": {
	//               "schema": {
	//                 "$ref": "#/components/schemas/openapi_test.createUserExample"
	//               }
	//             }
	//           }
	//         },
	//         "responses": {
	//           "200": {
	//             "description": "200 response",
	//             "content": {
	//               "application/json": {
	//                 "schema": {}
	//               }
	//             }
	//           }
	//         }
	//       }
	//     }
	//   },
	//   "components": {
	//     "schemas": {
	//       "openapi_test.createUserExample": {
	//         "type": "object",
	//         "properties": {
	//           "name": {
	//             "type": "string",
	//             "minLength": 2,
	//             "maxLength": 50,
	//             "pattern": "^[a-z]+$"
	//           },
	//           "email": {
	//             "type": "string"
	//           }
	//         },
	//         "required": [
	//           "name",
	//           "email"
	//         ]
	//       }
	//     }
	//   }
	// }
}

// ExampleDocument_ValidateResponse checks one observed JSON body against the
// declared response. A schema mismatch is a validation error, not a panic.
func ExampleDocument_ValidateResponse() {
	document, err := openapi.Generate(usersRegistry())
	if err != nil {
		fmt.Println("generate:", err)
		return
	}

	// The declared schema is an array of strings, so a string member conforms.
	fmt.Println(document.ValidateResponse("users.list", 200, []byte(`["ada","grace"]`)))

	err = document.ValidateResponse("users.list", 200, []byte(`[1]`))
	fmt.Println(errors.Is(err, openapi.ErrInvalid))
	fmt.Println(err)
	// Output:
	// <nil>
	// true
	// openapi: invalid body[0]: want a string
}
