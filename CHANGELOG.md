# Changelog

All notable changes to OpenAPI are documented here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and this project adheres
to [Semantic Versioning](https://semver.org/).

## [Unreleased]

## [0.3.0] - 2026-12-24

### Added

- `RequestComponent[T](rules ...validator.Metadata)` and
  `ResponseComponent[T]()` build a `Component` from a Go type. The component
  name is derived from the Go type name and matches the normalized DTO name a
  route descriptor records. Request
  components translate `required`, `length`, numeric `range`, `pattern` and
  string `enum` validator metadata into schema keywords; runtime-only rules,
  rules belonging only to a non-default group, patterns whose Go and JSON
  Schema dialects differ, and rules a schema cannot express are left out. A
  rule for a field that does not exist is an error. Fields from the path,
  query, headers or uploads are not part of the request body component.
- `Schema` gains `MinLength`, `MaxLength`, `Pattern`, `Minimum` and `Maximum`.
  They are validated, rendered by `Document.JSON`, enforced by
  `Document.ValidateResponse` and compared by `Diff`. Bounds are pointers so a
  limit of zero differs from no limit.
- `Diff` treats a stricter keyword rule as breaking in a request and a looser
  one as breaking in a response; an added pattern is stricter, a removed one is
  looser, and a changed pattern is breaking in both directions.
- `validator` v0.2.0 is now a direct dependency, importing only its rule
  metadata.
- `RequestComponent` and `ResponseComponent` accept slice, pointer and generic
  Go types. Component names are derived from the Go type name by one
  deterministic function (already-valid names are unchanged), and descriptor
  DTO names are normalized with the same function so generic DTOs such as
  `Page[User]` connect to their components. Descriptor projection publishes a
  nullable array of `$ref` to a declared component for `[]X`, and composes
  `[][]X`, `*X` and `[]*X` the same way for requests and responses. Nullable
  references are rendered as `anyOf` with a `null` type.

### Fixed

- Descriptor projection no longer publishes a JSON request body for routes that
  have none. A body is published when the descriptor declares content types or
  its request sources include a body or multipart source; sources naming only
  path, query or header suppress the body. With no recorded sources at all,
  `struct{}` input and `GET` or `HEAD` publish no body, and other inputs keep
  the previous JSON body. Updated `http` to v0.4.0.
- Patterns using `\d`, `\D`, `\w` or `\W`, outside or inside a character class,
  are now published. A quantifier directly after `^`, `$`, `|`, `(`, or `(?:`
  is refused as invalid in JSON Schema; `\s` and `\b` remain unpublished.
- Two Go types that derive one component name are rejected with a clear error
  instead of sharing a schema. This includes two packages with the same last
  name, where Go calls both types `store.User`, and DTO names that normalize to
  the same component name. Adding only one of two such types as a component is
  not detected; the documentation describes this limit.

## [0.2.0] - 2026-12-22

### Changed

- **Breaking:** `descriptor.Descriptor.ID` is a kind-prefixed string
  (`route:users.list`, `dto:User`) instead of a `contracts.QualifiedID`, and
  `descriptor.Namespace` is removed. The qualified identifier forced every name
  through a lowercase alphabet, so components named `User` and `user` collapsed
  into one ID and were rejected as duplicates. `Validate` now also checks that
  the ID prefix names the descriptor's kind.
- Updated `http` to v0.2.0 and `jsonetto` to v0.2.1.

## [0.1.1] - 2026-12-03

### Fixed

- The module builds from the published `contracts`, `http`, `jsonetto` and
  `validator` modules instead of `replace` directives that pointed at checkouts
  beside this repository. A `replace` is resolved only in the main module, so
  the stand-ins were invisible to a consumer and fatal to CI: `go build` failed
  with "replacement directory ../contracts does not exist".

## [0.1.0] - 2026-12-02

### Added

- Repository skeleton: README, LICENSE (BSD-3-Clause), AGENTS.md, SCAFFOLDING.md.
- `Registry`, `Operation`, `Schema` and the rest of the input vocabulary, with
  `Validate` on every value and `Generate` producing a classified OpenAPI 3.1.0
  `Document`.
- Descriptor projection: `RegistryFromDescriptors` and `GenerateFromDescriptors`
  map `http.RouteDescriptor` values onto the registry vocabulary. A DTO with no
  declared component is published as `SchemaUnknown` rather than guessed.
- `Document.JSON`: stable ordered OpenAPI JSON through jsonetto. The same
  document renders the same bytes on every run and platform.
- `Diff` and `Report`: compatibility classification for operations, parameters,
  request and response media types, responses, security requirements and
  schemas, with `Report.Err` wrapping `ErrIncompatible` for a CI gate.
- `Document.ValidateResponse`: syntactic validation of one observed JSON body
  against the declared response schema.
- Runnable examples for every primary entry point in `example_test.go`, and the
  importable `conformance` package for adapters that want the same checks.
- `descriptor` package: `route` and `DTO` intelligence nodes with contracts
  qualified IDs, schema versions, source spans and a `declared` evidence
  category.

### Notes

- v0.1.0 imports `contracts`, `jsonetto` and `http` (descriptor projection only).
  It never imports `github.com/concertalis/concertalis`.
- Not in v0.1.0: parsing third-party OpenAPI documents, JSON Schema keywords such
  as `oneOf`, `allOf` and `not`, non-JSON response bodies, and any CLI, server or
  file watcher.
