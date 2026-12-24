# OpenAPI documents generated from Go routes

A Go library that turns the route and type registry a runner already holds into
an OpenAPI 3.1 document and compares two documents for compatibility. It is for
teams that want the published document and the handler that serves it to come
from one source, and a diff that says breaking or non-breaking without
formatting noise.

> **Status: v0.3.0.** Generation, components from Go types, ordered JSON, compatibility diffing and
> response conformance are implemented and released. The
> [public contract ADR](adr/0001-public-contract.md) fixes the v0.3.0 surface.

## What belongs here

`openapi` turns the route and type registry a runner already holds into an
OpenAPI document, and compares two documents for compatibility:

- **Generation.** Emit an OpenAPI document from the same routes and types the
  runtime serves, so the document and the handler cannot drift. A route whose
  input only reads path, query or header fields publishes no request body.
- **Components from Go types.** Build request and response components from the
  DTO types and validator metadata the server already uses, following
  `encoding/json`, instead of writing the same rules by hand again. Slice,
  pointer and generic DTO types get deterministic valid component names, and a
  list response projects to a nullable array of references to its declared
  element component.
- **Compatibility diffing.** Classify a change between two documents as
  breaking or non-breaking with a stable, machine-readable report. Stricter
  scalar bounds break requests; looser ones break responses.
- **Deterministic output.** The same registry always produces the same
  document, byte for byte, so it can be checked into review.

```mermaid
flowchart LR
    Desc["httpx.RouteDescriptor"] -->|"projected"| Registry["Registry"]
    Comp["Component"] --> Registry
    Registry --> Operation["Operation"]
    Operation --> Schema["Schema"]
    Registry -->|"Generate"| Document["Document"]
    Document -->|"Document.JSON"| JSON["ordered JSON"]
    Document -->|"Diff"| Report["Report<br/>Change / Compatibility"]
```

The registry is the only input, so everything the diff can see is already fixed
by the route descriptors and components that produced the two documents.

Anything that only one consumer needs stays with that consumer. The layer stays
dependency-light: `jsonetto`, `http` and `validator` are the only direct
ecosystem imports. `http` is used to project its route descriptors and
recognise upload fields; `validator` supplies only rule metadata, which
`RequestComponent` translates into schema keywords. Runtime-only rules and rules
in a non-default group are left out, and a pattern is published only when Go and
JSON Schema agree on its meaning.

The component name is derived from the Go type name by one deterministic
function: names that are already valid stay the same, slice and pointer markers
become words such as `List-` and `Ptr-`, and generic arguments become part of the
name. Descriptor projection uses the same function, so `Page[User]` and other
generic DTOs connect to their components. Two different Go types that derive one
component name are an error, including two packages with the same last name that
both call their type `store.User`.

**Known limit:** when routes use both types and you add only one of them as a
component, routes of the other type reference it too, without an error. The route
descriptor has no import path to tell them apart. Give one of the types another
name in that case.

A route whose DTO is `[]X` publishes a nullable array of `$ref` to the declared
`X` component when `X` is declared; `[][]X`, `*X` and `[]*X` compose the same
nullable shapes for requests and responses. A nullable reference is rendered as
an `anyOf` of the reference and a `null` type.

`RequestComponent` follows `encoding/json` for names, tags, embedded structs,
pointers, slices, `[]byte`, `time.Time` and custom marshalers, and excludes
fields bound from the path, query, headers or uploads. A rule a schema cannot
express, a runtime-only rule and a rule in a non-default group are left out, and
a pattern is published only when Go and JSON Schema agree on its meaning: `\d`,
`\D`, `\w` and `\W` are allowed, also inside character classes, while `\s` and
`\b` stay refused and a quantifier directly after `^`, `$`, `|`, `(`, or `(?:`
is invalid in JSON Schema. A rule containing `\s`, such as
`^[^@\s]+@[^@\s]+\.[^@\s]+$`, is enforced by the server but not published; write
it as `^[^@ ]+@[^@ ]+\.[^@ ]+$` when it must appear in the document.

## Module

```text
github.com/concertalis/openapi
```

## Install

```bash
go get github.com/concertalis/openapi
```

## Development

Drun is the project entrypoint:

```bash
xdrun --list
xdrun ci
```

`xdrun ci` runs formatting, static analysis, linting, tests, security checks and
the strict documentation build. The library has no CLI, so there is no binary to
build or package.

## License

BSD-3-Clause. See [LICENSE](https://github.com/concertalis/openapi/blob/master/LICENSE).

---

Part of the Concertalis ecosystem. A Phillarmonic Software project.
