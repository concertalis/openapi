# OpenAPI

**Documentation:** <https://concertalis.github.io/openapi/> — guides, the public contract ADR and the API reference.

OpenAPI contract generation from the same route and type registry as runtime, with compatibility diffing.

> **Status: v0.3.0.** Generation, components from Go types and `validator` rules,
> stable ordered JSON, compatibility diffing, response conformance and intelligence descriptors are implemented and released
> as v0.3.0. The public API is fixed by the
> [public contract ADR](docs/adr/0001-public-contract.md), which builds on the
> Concertalis ecosystem specification (§4 OpenAPI), maintained privately.
> Before v1.0 a minor version may contain breaking changes, which the
> [changelog](CHANGELOG.md) marks.

## Module

```text
github.com/concertalis/openapi
```

## Usage

Generate a document from descriptors a runner already holds:

```go
document, err := openapi.GenerateFromDescriptors(descriptors, components, info)
if err != nil {
	return err
}
data, err := document.JSON()
```

A route gets a request body only when its descriptor declares content types or
its request sources include a body or multipart source. A route whose input
only reads path, query or header fields publishes no `requestBody`.

Build a component from a Go type and the `validator` rules that guard it instead
of writing the schema by hand. The component name is derived from the Go type
name by one deterministic function, and descriptor DTO names are normalized
with the same function, so a route finds its component:

```go
component, err := openapi.RequestComponent[CreateUserRequest](schema.Metadata()...)
if err != nil {
	return err
}
response, err := openapi.ResponseComponent[UserResponse]()
if err != nil {
	return err
}
document, err := openapi.GenerateFromDescriptors(
	router.Descriptors(),
	[]openapi.Component{component, response},
	info,
)
```

A Go type name that is already a valid component name keeps its spelling; slice,
pointer and generic syntax is rewritten deterministically, so `Page[User]` has a
valid derived name. Two different Go types that derive the same name are an
error: a duplicate component name is rejected, including when two packages with
the same last name both call their type `store.User`.

**Known limit:** when routes use both types and you add only one of them as a
component, routes of the other type reference it too, without an error. The route
descriptor has no import path to tell them apart. Give one of the types another
name in that case.

A route returning `[]User` publishes a nullable array of `$ref` to the declared
`User` component; `[][]X`, `*X` and `[]*X` compose the same way for responses and
requests. A Go slice can be null and a pointer can be null, so these shapes are
nullable, and a nullable reference renders as `anyOf` of the reference and
`{"type": "null"}`.

`RequestComponent` follows `encoding/json` for names, tags, embedded structs,
pointers, slices, `[]byte`, `time.Time` and custom marshalers, and excludes
fields bound from the path, query, headers or uploads. A rule a schema cannot
express, a runtime-only rule and a rule in a non-default group are left out; a
pattern is published only when Go and JSON Schema read it the same way: `\d`,
`\D`, `\w` and `\W` are allowed, also inside character classes, while `\s` and
`\b` are not. A rule containing `\s`, such as a typical email pattern, is still
enforced by the server but omitted from the document; write
`^[^@ ]+@[^@ ]+\.[^@ ]+$` instead of `^[^@\s]+@[^@\s]+\.[^@\s]+$` when the
pattern must be published. Fields whose shape cannot be described honestly
become `SchemaUnknown`.

`Generate` accepts a `Registry` directly when the caller builds the vocabulary
itself. `Diff` compares two valid documents and classifies every change:

```go
report, err := openapi.Diff(old, next)
if err != nil {
	return err
}
if err := report.Err(); err != nil {
	return err // errors.Is(err, openapi.ErrIncompatible)
}
```

`Document.ValidateResponse` checks one observed JSON body against the response
schema it declares. It is a syntactic check of one response, not a proof that
every handler conforms.

[example_test.go](example_test.go) holds runnable examples for `Generate`,
`GenerateFromDescriptors`, `Diff`, `Document.JSON` and
`Document.ValidateResponse`. The [conformance](conformance) package exposes the
same document and response checks for an adapter to run in its own test suite,
and [descriptor](descriptor) exports the `route` and `DTO` nodes the intelligence
graph ingests.

## Place in the ecosystem

| | |
|---|---|
| Layer | web |
| Umbrella milestone | M2 |
| Ecosystem dependencies | `contracts`, `jsonetto`, `http` (descriptor projection), `validator` (rule metadata) |
| Optional adapters | none |
| Used by | none |

## Not included

v0.3.0 does not parse third-party OpenAPI documents, model JSON Schema keywords
such as `oneOf`, `allOf` and `not`, or validate non-JSON response bodies. It has
no CLI, server, file watcher or analyzer.

Every Concertalis component works without the framework distribution, an LLM,
MCP, a network connection or telemetry.

## License

BSD-3-Clause. See [LICENSE](LICENSE).

---

Part of the Concertalis ecosystem. A Phillarmonic Software project.
