# ADR 0001: The OpenAPI public contract

- **Status:** Accepted
- **Date:** 2026-12-02
- **Deciders:** Phillarmonic Software
- **Scope:** the v0.1.0 public API of `github.com/concertalis/openapi`
- **Sources:** ecosystem specification §2, §4, §9 and §12.1; upstream ADRs
  `contracts/docs/adr/0001-public-contract.md` and
  `jsonetto/docs/adr/0001-public-contract.md`

## Context

The specification gives `openapi` one job: "generate versioned contracts from the
same route/type registry as runtime. Include security, examples, errors, required
fields and media types. Detect schema-name collisions and incompatible API
changes; export stable ordered JSON via Jsonetto. Test actual responses against
declared contracts. Dynamic routes and custom serializers require explicit schema
providers or an unknown marker. Do not claim complete reflection-free support for
arbitrary user serializers."

The dependency table in §2 allows `openapi` to import `contracts` and
`jsonetto`. §2 draws the edge `http → openapi`, and the `http` ADR records that
the reverse import is allowed without a cycle: `RouteDescriptor` is a plain
values struct that carries no router, listener or middleware. v0.1.0 therefore
imports `http` for one descriptor projection (§4) while keeping the document
model its own; `openapi` still never accepts a router, serves a request or
dispatches one. The amendment at the end records that edge and the local
`SchemaVersion`.

Three failure modes matter:

- **A second route model.** If `openapi` defined routes that only it understands,
  every consumer would translate twice, and the document would drift from the
  thing that actually serves requests. The input types here must be the smallest
  honest projection of a typed route, not a parallel framework.
- **A false promise of completeness.** Reflection over an arbitrary serializer
  cannot see a dynamically built map or a streaming body. The specification
  demands an explicit unknown marker instead of a claim that every response is
  described.
- **A noisy diff.** Compatibility diffing is only useful when it is deterministic
  and when "breaking" means one thing. An algorithm that flags formatting churn
  trains reviewers to ignore it.

Section 4 also fixes the descriptor vocabulary a route carries: method, pattern,
handler symbol, DTO references, content types, status/error schemas, auth
requirements, rate policy and source ranges. Only the parts that change the
published document belong in this contract; handler symbols, rate policy and
source ranges feed the intelligence graph, not a client-facing OpenAPI file.

`jsonetto` supplies order-preserving JSON output and `http` supplies the route
descriptor the generator consumes. `contracts` was intended to supply the
schema-version value, but it has not published a package, so v0.1.0 defines that
three-field value itself; the amendment records the deviation.

This ADR decides what v0.1.0 publishes, the rule a future addition has to pass,
and the exact compatibility verdict the diff returns.

## Decision

### 1. One package, one direction

The module publishes a single root package, `openapi`. It holds the input
vocabulary (`Registry`, `Operation`, `Schema`), the generated value (`Document`)
and the compatibility report. Consumers import it; it imports `jsonetto` and
`http` from the ecosystem, the latter only for the descriptor projection.

The package name is `openapi`, which is not a standard-library package name.
Checked against the installed toolchain:

```console
$ go version
go version go1.27.4 darwin/arm64
$ go list std | grep -Ex 'openapi'
$ echo $?
1
```

The grep matches nothing, so a call site that imports this package never shadows a
standard-library name. It also does not collide with the `http` package name,
which is a separate import.

### 2. The admission test

A type or function enters the package only when all four hold:

1. It is needed to describe, generate or compare an API contract. A route
   registry feature that does not change the document stays in `http`.
2. It is a value or a pure function over values. Construction and validation
   yes; listening sockets, middleware execution and file I/O no.
3. Its zero value is documented, and no function panics on caller input.
4. It adds no import outside the standard library, `jsonetto` and `http`
   (descriptor projection only).

Interfaces stay in their consumers. `openapi` publishes concrete values, so
`http` can construct them without an implementation being injected back.

### 3. API sketch for v0.1.0

Every exported identifier of v0.1.0 appears below. The sketch is the shipped
surface; the compile probe that first checked it has been deleted.

```go
package openapi

import (
	"encoding/json/jsontext"
	"errors"

	httpx "github.com/concertalis/http"
)

// ErrInvalid is wrapped by every value that fails validation.
var ErrInvalid = errors.New("openapi: invalid value")

// ErrIncompatible is wrapped by a report that contains a breaking change.
var ErrIncompatible = errors.New("openapi: incompatible change")

// --- Versions ------------------------------------------------------------

// SchemaVersion is a major.minor.patch version of a shared schema. Its shape
// matches contracts.SchemaVersion; see the amendment on why v0.1.0 defines it.
type SchemaVersion struct {
	Major uint32
	Minor uint32
	Patch uint32
}

func (v SchemaVersion) String() string

// --- Documents -----------------------------------------------------------

type Info struct {
	Title       string
	Description string
	Version     SchemaVersion
}

func (i Info) Validate() error

type Document struct {
	Operations []Operation
	Components []Component
	Info       Info
	OpenAPI    SchemaVersion
}

func (d Document) Validate() error
func (d Document) JSON() ([]byte, error)
func (d Document) ValidateResponse(operationID string, status int, body []byte) error

// --- Registry input ------------------------------------------------------

type Registry struct {
	Operations []Operation
	Components []Component
	Info       Info
}

func (r Registry) Validate() error
func Generate(registry Registry) (Document, error)

// RegistryFromDescriptors projects http route descriptors onto Registry.
// GenerateFromDescriptors is the descriptor-facing form of Generate.
func RegistryFromDescriptors(descriptors []httpx.RouteDescriptor, components []Component, info Info) (Registry, error)
func GenerateFromDescriptors(descriptors []httpx.RouteDescriptor, components []Component, info Info) (Document, error)

// --- Operations ----------------------------------------------------------

type Method string

const (
	MethodGet     Method = "GET"
	MethodPost    Method = "POST"
	MethodPut     Method = "PUT"
	MethodPatch   Method = "PATCH"
	MethodDelete  Method = "DELETE"
	MethodHead    Method = "HEAD"
	MethodOptions Method = "OPTIONS"
	MethodTrace   Method = "TRACE"
)

func ParseMethod(s string) (Method, error)
func (m Method) String() string
func (m Method) Validate() error

type Location uint8

const (
	LocationPath Location = iota + 1
	LocationQuery
	LocationHeader
	LocationCookie
)

func (l Location) String() string

type Parameter struct {
	Name     string
	Schema   Schema
	In       Location
	Required bool
}

func (p Parameter) Validate() error

type MediaType struct {
	Type    string
	Schema  Schema
	Example jsontext.Value
}

func (m MediaType) Validate() error

type Response struct {
	Description string
	Content     []MediaType
	Status      int
}

func (r Response) Validate() error

type SecurityRequirement struct {
	Scheme string
	Scopes []string
}

func (s SecurityRequirement) Validate() error

type Operation struct {
	ID         string
	Method     Method
	Path       string
	Summary    string
	Parameters []Parameter
	Request    []MediaType
	Responses  []Response
	Security   []SecurityRequirement
	Deprecated bool
}

func (o Operation) Validate() error

type Component struct {
	Name   string
	Schema Schema
}

func (c Component) Validate() error

// --- Schemas -------------------------------------------------------------

type SchemaKind uint8

const (
	SchemaObject SchemaKind = iota + 1
	SchemaArray
	SchemaString
	SchemaInteger
	SchemaNumber
	SchemaBoolean
	SchemaNull
	SchemaReference
	SchemaUnknown
)

func (k SchemaKind) String() string

type Property struct {
	Name   string
	Schema Schema
}

type Schema struct {
	Items      *Schema
	Ref        string
	Format     string
	Properties []Property
	Required   []string
	Enum       []string
	Kind       SchemaKind
	Nullable   bool
}

func (s Schema) Validate() error
func (s Schema) IsZero() bool

// --- Compatibility -------------------------------------------------------

type ChangeKind uint8

const (
	ChangeAdded ChangeKind = iota + 1
	ChangeRemoved
	ChangeModified
)

func (k ChangeKind) String() string

type Compatibility uint8

const (
	Compatible Compatibility = iota + 1
	Breaking
)

func (c Compatibility) String() string

type Change struct {
	Path          string
	Message       string
	Kind          ChangeKind
	Compatibility Compatibility
}

type Report struct {
	Changes []Change
}

func (r Report) Breaking() []Change
func (r Report) IsCompatible() bool
func (r Report) Err() error

func Diff(old, next Document) (Report, error)

// --- Errors --------------------------------------------------------------

type ValidationError struct {
	Field   string
	Problem string
}

func (e *ValidationError) Error() string
func (e *ValidationError) Unwrap() error

type IncompatibleError struct {
	Changes []Change
}

func (e *IncompatibleError) Error() string
func (e *IncompatibleError) Unwrap() error
```

The compile probe that carried this sketch has been deleted, as the
Consequences section required. `jsonetto.Object` replaced its ordered-object
stand-in. `SchemaVersion` stayed local because `contracts` has not published a
package; the amendment records that decision and the `http` descriptor edge.
The signatures above are the shipped v0.1.0 surface.

### 4. Semantics the sketch does not carry

**Info.** `Title` is required and at most 256 bytes. `Description` is optional.
`Version` is the published contract version, not the OpenAPI specification
version, and must not be zero. A document with no operations is legal: a runner
that serves nothing still has a title and a version.

**Version type.** `SchemaVersion` is a three-field value with the same shape as
`contracts.SchemaVersion` and renders `major.minor.patch`. v0.1.0 defines it in
this package because `contracts` has not published one; the amendment explains
why that is a recorded deviation and why changing the field to the contracts
type later is a major version.

**Media types and examples.** A `MediaType` carries a bare `type/subtype`, one
schema and an optional `Example` holding exactly one JSON value. A non-empty
example is published under `content.<type>.example`; nil publishes none. The
example is illustrative, never a contract, and an invalid JSON value is a
validation error.

**Descriptor projection.** `RegistryFromDescriptors` maps each
`httpx.RouteDescriptor` to one `Operation`. The method is parsed canonically;
the descriptor name becomes `ID`, and a stable identifier is derived from method
and pattern when the name is empty; `{name}` segments become required string
path parameters; request and response DTO names become `$ref`s when a matching
component exists and `SchemaUnknown` otherwise; a non-2xx status prefers the
descriptor's error schema; permissions become one `permissions` security
requirement whose scopes are the permissions. A descriptor carries no schema
shape, so an unmatched DTO is published as unknown rather than guessed.
`GenerateFromDescriptors` performs the projection and generation in one call,
and a malformed descriptor is reported with its index in the field path.

**Methods and locations.** `ParseMethod` accepts the eight canonical upper-case
methods and returns a `*ValidationError` for anything else, including lower-case
input. `Method.String` and `Location.String` render the canonical spelling used in
the document. Unknown `Location` values are invalid in a `Parameter`; the zero
value names nothing.

**Operations.** `ID` is a stable operation identifier matching
`[A-Za-z][A-Za-z0-9_.-]*` and at most 128 bytes; it is what a generated client
calls the method. `Path` starts with `/`. Every `{name}` in a path has exactly one
`LocationPath` parameter with the same name, and that parameter is required;
every path parameter appears in the path. Parameter names are unique per
`(Name, In)`. Responses are unique by status, at least one response exists, and
`Description` is non-empty because OpenAPI requires it. Request media types are
unique by `Type`. Security requirements are unique by `Scheme`.

**Schemas.** `Schema` describes the JSON Schema 2020-12 subset this module emits:
object with ordered properties and required names, array with one item schema,
the five scalar JSON types, a named component reference, and an unknown marker.
`IsZero` reports `Kind == 0`. `Validate` requires a known kind; for
`SchemaObject`, property names are unique, every `Required` name is a declared
property, and `Ref`/`Items` are empty; for `SchemaArray`, `Items` is non-nil and
valid; for `SchemaReference`, `Ref` names an existing component shape and every
other field is empty; for `SchemaUnknown`, no claim is made and every other field
is empty. `Format` is only legal on string, integer and number schemas, and `Enum`
only on strings. `Nullable` is legal on the five scalar kinds, object and array; a
reference and the unknown marker carry no sibling claims.

**Components.** A component name matches `[A-Za-z][A-Za-z0-9_.-]*`, is unique in
the document, and at most 128 bytes. A reference anywhere in the document,
including inside a nested property, must resolve to a declared component. That is
the schema-name collision and dangling-reference check §4 asks for.

**Registry and generation.** `Registry` is the input: the metadata, operations
and named schemas a runner already holds. `Generate` validates the registry,
copies the slices so later mutation of the input cannot change the document, sets
`OpenAPI` to `3.1.0`, and validates the result. It performs no I/O, starts no
server and reads no files. `Document.Validate` repeats the registry checks plus
the `3.1.0` requirement, so a hand-built document is checked as strictly as a
generated one.

**Stable ordered JSON.** `Document.JSON` renders the document with a fixed
top-level order (`openapi`, `info`, `paths`, `components`), operations in
registry order, parameters and responses in declaration order, schema properties
in declaration order and components in declaration order. It escapes strings
according to RFC 8259 and never iterates a Go map, so the same document produces
the same bytes on every run and platform. `jsonetto.Object` is the implementation
vehicle; the contract is the byte stability, not a particular pretty-print.

**Compatibility.** `Diff` compares two valid documents and returns a `Report`.
Operations are matched by `(Method, Path)`. A change to `ID` on a matched
operation is breaking because generated client method names change. Request and
response schemas are compared field by field, and the verdict follows the tables
below. A named component is compared with the request rules, because one component
can be shared by a request and a response and the stricter verdict is the safe one
for a shared shape. `Path` in a `Change` is a dotted path over the generated
document, for example `paths./users.post.parameters.query.limit` or
`components.User.properties.email`. `Report.Breaking` returns only the breaking
changes in document order; `Report.IsCompatible` is true when that slice is
empty; `Report.Err` returns nil or an `*IncompatibleError` carrying those changes.

**Response conformance.** `Document.ValidateResponse(operationID, status, body)`
validates the document, looks up the operation by ID and the response by status, selects its
`application/json` media type, decodes the body with `encoding/json/v2`, and
checks the value against the schema, resolving component references. A missing
operation, a status the document does not declare, a response with no JSON media
type, malformed JSON and a schema mismatch are all `*ValidationError` values
wrapping `ErrInvalid`. A `SchemaUnknown` accepts any value and records that the
response was not proven against a contract. Validation is a syntactic check of
one observed response; it is not a proof that every handler returns a conforming
body.

### 5. Compatibility table

| Change | Verdict |
|---|---|
| Operation added | compatible |
| Operation removed | breaking |
| Operation ID renamed | breaking |
| Optional parameter added | compatible |
| Required parameter added | breaking |
| Parameter removed | breaking |
| Parameter made required | breaking |
| Parameter made optional | compatible |
| Request media type added | compatible |
| Request media type removed | breaking |
| Response status added | compatible |
| Response status removed | breaking |
| Response media type added | compatible |
| Response media type removed | breaking |
| Security requirement added | breaking |
| Security requirement removed | compatible |
| Schema kind, `Ref` or `Format` changed | breaking |
| `Nullable` narrowed (`true` to `false`) | breaking |
| `Nullable` widened (`false` to `true`) | compatible |
| Request property added, optional | compatible |
| Request property added, required | breaking |
| Request or response property removed | breaking |
| Response property added | compatible |
| Array item schema changed | per the schema rules above |
| Enum value added or removed | breaking |

The table is asymmetric on purpose: adding a response property is additive for a
reader, while adding a required request property rejects a request an old client
already sends. Where the specification leaves room, this contract chooses the
conservative verdict, because a false "compatible" is discovered in production
and a false "breaking" is discovered in review.

### 6. Error model

No function panics on caller input. Every validator returns `error`; every
parser returns `(value, error)`.

A malformed value returns a `*ValidationError` whose `Field` names the offending
part (`"info.title"`, `"operations[1].responses[0].status"`,
`"components.User.properties.email.kind"`) and whose `Problem` states the rule.
`Unwrap` returns `ErrInvalid`, so a caller can use
`errors.Is(err, openapi.ErrInvalid)` without matching strings. `Error` renders
`"openapi: invalid <field>: <problem>"` on one line.

`IncompatibleError` is not a validation failure: both documents may be valid and
the change still breaks clients. Its `Error` names the count and the first
breaking path, and `Unwrap` returns `ErrIncompatible`, so
`errors.Is(report.Err(), openapi.ErrIncompatible)` is the test a CI gate uses.
`Report.Err` returns `nil` for a compatible report.

A value that is well formed but wrong for the caller — an operation ID the
application does not serve, a body this run did not produce — is reported through
`ValidateResponse` as a validation error, because the mismatch is between a
declared contract and an observed value, which is exactly the layer this package
owns. Domain errors stay in the component that owns the domain.

### 7. Allowed ecosystem dependencies

`jsonetto` and `http`, with `contracts` deliberately not imported by v0.1.0:

| Component | Allowed direct ecosystem dependencies |
|---|---|
| `openapi` | `jsonetto`, `http` (descriptor projection only) |

`jsonetto` supplies the ordered `jsonetto.Object` that `Document.JSON`
encodes; every object key is unique because `Validate` has already rejected
duplicates, so `Object.Set` cannot fail on generated output. `http` supplies
`RouteDescriptor`, and only `generate.go` imports it. The router, listener and
middleware stay out of this module: the descriptor is a plain values struct, so
accepting it does not make the document model depend on the router. The `http`
ADR already records that `openapi` may import `http` without a cycle because
`http` remains a leaf, so the import runs downward from the web layer.

`contracts` is not imported. It has not published a package, and this module
must not be blocked on a repository it may not modify; `SchemaVersion` is
defined here with the same shape instead. The amendment records that deviation
from the §2 table, which lists `contracts` and `jsonetto`. Transitively the
module graph also includes `validator`, because `http` imports it; `openapi`
does not import `validator` and never calls it.

Everything else is the standard library. There are no optional adapters, no
nested modules and no build tags that add a dependency. The input vocabulary is
still a projection, so a second router implementation can target it by
constructing a `Registry` directly.

Nothing in the ecosystem may import `github.com/concertalis/concertalis` on this
module's behalf. A change that adds a third-party module fails review and is a
breaking change to the dependency budget.

### 8. Descriptor node kinds exported to the intelligence graph

None. `openapi` ships no analyzer and registers no custom node or edge kind for
§12.1. The graph kinds this component touches — `route` and `DTO` — are produced
by `http`'s analyzer from the runtime registry, because that is where the handler
symbols and source ranges live. `openapi` reads the same descriptors and publishes
a document; it mints no new graph vocabulary. `Document.JSON` is a build artifact,
not a descriptor, and the compatibility `Report` is a review artifact consumed by
CI, not a graph node.

If a later version adds an analyzer that maps operations back to symbols, that is
a new ADR, because it would put analysis in a module that today is pure values.

### 9. Milestone and compatibility

v0.1.0 lands in M2. The compile probe that held the sketch while the
dependencies were absent has been deleted; the package exports the identifiers
above. The first tagged release publishes exactly that surface. A subsequent
minor version may add identifiers, fields and enum values; a removal, a rename
or a signature change is a major version.
Adding a new required field to an exported struct is a breaking change, because a
caller using a keyed literal would still compile only if the field is optional;
this contract treats the structs as values, so a new field must have a documented
zero-value meaning.

## Non-goals

- **A router or HTTP runtime.** `openapi` does not serve, route, decode or
  dispatch requests. `http` owns that, and the edge between the modules points
  from `http` to `openapi`.
- **Arbitrary OpenAPI files.** v0.1.0 generates and diffs documents it can
  represent. Parsing third-party YAML or JSON documents is out: the dependency
  budget has no YAML parser, and a parser is a compatibility surface of its own.
- **Full JSON Schema.** The subset is the one the generator emits. Keywords such
  as `oneOf`, `allOf`, `not`, `patternProperties` and conditional schemas are not
  modelled; a consumer that needs them records the gap in a later ADR.
- **Completeness claims for dynamic routes.** An unmodelled serializer or a
  dynamic route is `SchemaUnknown`, which says "not described", never "described
  and safe".
- **A CLI, daemon, server or file watcher.** Generation is a function call. The
  executable concern belongs to the application or to a later tool that imports
  this module.
- **Non-JSON response bodies.** `ValidateResponse` checks JSON bodies. Streaming,
  multipart and binary responses are documented as unvalidated rather than
  half-checked.
- **Formatting and canonicalisation.** `Document.JSON` is stable and ordered; it
  is not RFC 8785 canonical JSON, and it does not preserve source formatting.
  Canonicalisation belongs to `jsonetto`.
- **Graph analysis.** No analyzer, no node kinds, no graph snapshot.

## Consequences

The module stays dependency-light: `go list -m all` reports the module, `http`,
`jsonetto` and (transitively) `validator`, which `http` imports. `openapi`
imports `http` and `jsonetto` directly. Adding a dependency is a visible
architectural event.

The input vocabulary is a projection rather than the router's own types. The
descriptor projection in `generate.go` is the adapter: `http` hands over plain
values, and a second router can target `Registry` directly. The `http` import is
confined to that one file, so the document model never sees the router.

The compatibility table is deliberately conservative. A harmless removal from a
request schema is still reported as breaking, so a team that wants a narrower
contract must take the major-version step. That is slower than letting the change
through, and it is the point: clients outside the repository are the ones who
discover a mistake here.

The compile probe has been deleted and the real package replaces it.

### Amendment (2026-12-02): local SchemaVersion and the http descriptor edge

Two premises in the decision above did not survive contact with the checkouts.

`contracts` has not published a package. The ADR assumed it would supply
`SchemaVersion`; importing it would not compile, and this module may not modify
another repository to make it compile. v0.1.0 therefore defines `SchemaVersion`
here with the same three fields and the same `major.minor.patch` rendering. The
shape is the contract; the type identity is not. Aliasing `contracts.SchemaVersion`
later changes the exported field type, so it is a major version, not a patch.

The §2 diagram and §7 said `http` imports this module and this module never
imports `http`. The `http` ADR (§Non-goals) records that the reverse edge is
allowed without a cycle, because `http` stays a leaf, and `RouteDescriptor` is a
plain values struct rather than the router. v0.1.0 imports `http` in
`generate.go` only, through `RegistryFromDescriptors` and
`GenerateFromDescriptors`. The document model remains the projection described
above, so a second router can still target `Registry` by constructing it. The §2
dependency table lists `contracts` and `jsonetto`, so both changes are recorded
deviations, not silent ones. The transitive `validator` module arrives through
`http` and is never imported here.

No earlier exported signature changed. `MediaType.Example` is an addition to a
struct that no release has published yet; its zero value means no example. The
compile probe was deleted when the real package landed, as the Consequences
section required.

## Specification examples

Section 4 contains one Go sample, the proposed router call:

```go
router.Post[CreateUserRequest, UserResponse]("/users", controller.Create).
    Name("users.create").RequirePermission("users.write").Status(201)
```

The specification labels it "proposed, not compiled", and it cannot compile. The
probe task compiled it verbatim under Go 1.27.4 and recorded the result:

```console
$ go build ./...
# specexample
./main.go:4:2: undefined: router
./main.go:4:14: undefined: CreateUserRequest
./main.go:4:33: undefined: UserResponse
./main.go:4:57: undefined: controller
```

### Amendment: the §4 sample is an `http` example, not an `openapi` one

The sample is not adopted here and no `openapi` identifier is derived from it. It
depends on `router`, `controller.Create` and a generic method chain that the `http`
contract has not fixed; adopting it would put the HTTP surface in this ADR. What
`openapi` takes from the section is the list of what a route descriptor carries,
reproduced as the `Operation` fields above. The parts OpenAPI does not publish
(handler symbol, rate policy, source range) stay with `http`. When `http` ratifies
its own contract, that ADR owns compiling or amending this sample.

No other Go code appears in §4, §9 or §12.1. The §9 jsonetto sample and the §12.3
diagnostic JSON belong to those components' contracts, not to this one. There is
therefore no openapi example in the specification whose failure to compile needs an
amendment beyond the record above; the router sample is the one cross-section
example this ADR declines to adopt.

### Amendment (2026-12-02): the contracts dependency and the descriptor export

Two premises changed after the release-candidate wave.

`contracts` now publishes a package: `QualifiedID`, `SourceSpan` and
`SchemaVersion`, with validation and JSON marshalling. The new subpackage
`descriptor` imports it instead of restating a three-field version. §7 is
therefore amended to `jsonetto`, `http` and `contracts`. The root package keeps
its local `SchemaVersion`, because changing the exported `Info.Version` field to
another type would break every caller; that remains the major-version step §9
and the earlier amendment describe.

`openapi` now exports intelligence descriptors. `descriptor.Descriptor` carries
the §12.1 node fields it can honestly fill: a `contracts.QualifiedID`, a
`contracts.SchemaVersion`, a `contracts.SourceSpan` and an evidence category.
Two entry points build them: `descriptor.FromDocument` for a generated document
and `descriptor.FromRoutes` for the http route descriptors it came from, which
is the only way a route gets a real source span. `descriptor.JSON` renders one
ordered array. Building a descriptor runs no constructor and reads no file.

The node kinds are `route` and `DTO`, the two kinds intelligence owns for this
layer. The package spells the literals and does not import `intelligence`, so it
mints no vocabulary; a test cross-checks both names against
`../intelligence/docs/adr/0001-public-contract.md`. §8's "None" therefore becomes
"two descriptors, no new kinds": a descriptor is a claim made at registration,
recorded with confidence `declared`, and never a proof of runtime behavior.

The amendment is additive. No root-package signature changed, and a consumer
that ignores the subpackage sees the same v0.1.0 surface.

### Amendment (2026-12-03): kind-prefixed node IDs

`descriptor.Descriptor.ID` is a `string` rendered as `<kind-prefix>:<subject>`
(`route:users.list`, `dto:User`), and `descriptor.Namespace` is gone. This one is
not additive: the field type changes and a constant is removed.

The reason is the encoding. `contracts.QualifiedID` admits only
`[a-z0-9]([a-z0-9._-]*[a-z0-9])?` in each part, so the projection built every
identifier with `strings.ToLower(name)`. Two components named `User` and `user`
then produced one identifier and were rejected as a duplicate ID, and an
operation ID stopped being readable in the graph. The previous amendment's
"one identifier form across the ecosystem" premise was right about the want and
wrong about the type: the identifier form is shared through the grammar, not
through `QualifiedID`.

Container ADR 0003 §4 fixes the grammar in full and names this package's
case-folding as the evidence. `Validate` now also requires the ID prefix to name
the descriptor's kind, so the two fields cannot disagree. The module is at
v0.1.1, so this lands as v0.2.0; the reference page follows the compatibility
pin when that release is made.

### Amendment (2026-12-22): breaking changes before v1.0

Section 9 called a removal, a rename or a signature change a major version. That
rule applies from v1.0. Until then such a change is a minor version, and the
changelog marks it as breaking; v0.2.0 is the first.

## Validation

```console
$ test -s docs/adr/0001-public-contract.md
$ go vet ./...
$ go test -race ./...
$ xdrun ci
```

The first command is the plan's check that this record is not empty. The second
and third pass against the shipped package. `xdrun ci` runs the whole gate,
including the strict documentation build that this page is part of.

### Amendment (2026-12-24): request bodies and components from Go types

- **Status:** Accepted on 2026-12-24
- **Deciders:** Andy

The v0.1.0 descriptor projection published a JSON request body for every route
that named a request DTO, including a `GET` route whose DTO only carried a path
parameter or a `struct{}` input. A descriptor now publishes a request body only
when it declares content types or its recorded request sources contain
`SourceBody` or `SourceMultipart`. When the descriptor records sources and
neither is present, the operation has no body.

`http` v0.3.0 records no sources for a map, slice or `json.RawMessage` input
even though the router reads its body. With no recorded sources, projection
publishes no body for `struct{}` input and for `GET` and `HEAD`, and otherwise
keeps the previous JSON body. Andy accepted this amendment on 2026-12-24. Existing accepted text above is unchanged.

### Amendment (2026-12-24): components from Go types and validator metadata

- **Status:** Accepted on 2026-12-24
- **Deciders:** Andy

A route, its Go DTO and its `validator` schema already state the request shape
three times. The projection now builds a `Component` from the Go type and reads
the validator rules from `validator.Schema.Metadata()`:

```go
func RequestComponent[T any](rules ...validator.Metadata) (Component, error)
func ResponseComponent[T any]() (Component, error)
```

The component name is `reflect.TypeFor[T]().String()`, the same DTO name a
route descriptor records, so the two connect through the existing `$ref`
resolution with no registry or global side table. A type whose name is not a
valid component name is an error. The functions are pure values over types:
they start no server, read no file and import no other component.

**Dependencies.** §7's direct dependency table is amended to include
`validator` v0.2.0, which already arrives transitively through `http`. `openapi`
imports only its rule metadata; it never runs validation. `http` is imported by
`generate.go` for descriptors and by `component.go` only to recognise
`httpx.Upload` fields, which are excluded from the request body component.

**Go type to schema.** The encoder follows `encoding/json` rather than the Go
field names: JSON tag names and valid tag characters, `json:"-"`, `omitempty`
and `omitzero`, the `string` option, embedded structs with the same field
dominance rules (including tagged and nil-able embedded pointers), unexported
fields, pointers, slices and arrays, `[]byte` as a nullable base64 string with
format `byte`, maps and interfaces as `SchemaUnknown`, `time.Time` as a string
with format `date-time`, `json.Number` as a number, and types with their own
`MarshalJSON` or `MarshalText` according to what the encoder actually does: a
`MarshalJSON` type is `SchemaUnknown` because its output cannot be inspected, a
`MarshalText` type is a string, and a pointer-receiver marshaler applies where
`encoding/json` invokes it. A nil slice or pointer can encode null and is
nullable. A type that contains itself stops at `SchemaUnknown` instead of
looping. Anything that cannot be described honestly is `SchemaUnknown`, never a
guessed object.

**Required and nullable.** A response field is required when it has neither
`omitempty` nor `omitzero`, and a field promoted through a nil-able embedded
pointer is not required because the encoder can omit it. A request field is
required only when a `Required` rule names it. `validator.Required` rejects an
absent or null value, so a required field is not nullable even when its Go type
is a pointer or slice; an optional pointer or slice stays nullable. Fields read
from the path, query, headers or uploads are not part of the body component.

**Validator metadata.** Built-in rules map to the new `Schema` keywords:
`required` to the required list, `length` to `minLength` and `maxLength`,
numeric `range` to `minimum` and `maximum`, `pattern` to `pattern`, and string
`enum` to `enum`. `length` counts Unicode code points in `validator`, matching
JSON Schema `minLength` and `maxLength`, so the bounds are copied unchanged. A
rule for a field that does not exist is a `*ValidationError`. A rule whose
`Metadata.RuntimeOnly` is true, a rule that belongs only to a non-default group,
and a rule a schema cannot express (for example a string range or a non-string
enum) are left out; the guide and glossary state that. Multiple length or range
rules intersect. A `pattern` is published only when it means the same in both
dialects: the generator accepts a strict shared subset (anchors, grouping and
alternation, ordinary character classes and ranges, repetition, and escaped
regular-expression punctuation) and omits Go-specific syntax and escapes such
as `\s` whose class differs in ECMA-262.

**Schema keywords.** `Schema` gains `MinLength *int`, `MaxLength *int`,
`Pattern string`, `Minimum *float64` and `Maximum *float64`. Nil pointers and an
empty pattern mean no constraint, so zero remains a real bound. `Validate`
allows length and pattern only on strings and minimum/maximum only on integers
and numbers, rejects negative or inverted bounds, non-finite numbers and
patterns that do not satisfy the shared dialect check. `Document.JSON` renders
the keywords in a fixed order; `Document.ValidateResponse` enforces them (code
points for lengths); `Diff` compares them.

**Diff direction.** A stricter keyword rule breaks clients of a request and a
looser one breaks clients of a response. Raising or adding a lower bound and
lowering or adding an upper bound are stricter; the opposite changes are
looser. An added pattern is stricter, a removed pattern is looser, and two
different patterns cannot be ordered so a changed pattern is breaking in both
directions, as an enum change already is. A named component keeps the request
comparison rule §4 chose for a shared shape.

No existing signature changed. The new fields are additions with zero-value
meaning "absent"; the two functions and the `validator` edge are additive. A
runnable example shows one Go type, one validator schema and the document made
from both. Andy accepted this amendment on 2026-12-24.

### Amendment (2026-12-24): list DTOs, derived names and pattern dialect

- **Status:** Accepted on 2026-12-24
- **Deciders:** Andy

This amendment extends the component and descriptor contract with composite DTO
names and the shared pattern dialect. Existing accepted text above is unchanged.

**Component names.** `RequestComponent` and `ResponseComponent` no longer reject
a Go type whose name is not a valid component name. One deterministic function
derives the component name from `reflect.TypeFor[T]().String()`: a name already
valid under the component rule is returned unchanged, while slice, pointer and
generic syntax is rewritten into valid hyphenated words (`[]app.User` becomes
`List-app.User`, `*app.User` becomes `Ptr-app.User`, and
`app.Page[example.test/app.User]` becomes
`app.Page-Of-example.test-app.User`). Descriptor projection normalizes DTO names
with the same function, so generic DTOs connect to the component built for the
same Go type. A derived name is capped at 128 bytes with a deterministic hash
suffix. Two different Go type names that derive one component name are an error
in descriptor projection, and adding two components with one name—including two
Go types from packages with the same last name, where Go calls both
`store.User`—is rejected as a schema-name collision with a clear duplicate
message. One case is not detected: when both types are used in routes and only one
of them is added as a component, routes of the other type also reference it. The
`http` descriptor records the DTO name without its import path, so projection
cannot tell the two types apart.

**Lists and pointers in descriptors.** A DTO name made of leading Go `[]` and
`*` markers around a declared component is projected structurally instead of
requiring a component with the same marker name: `[]X` becomes a nullable array
of `$ref` to `X`, `[][]X` nests nullable arrays, `*X` becomes a nullable
reference, and `[]*X` composes both, for requests as well as responses. A slice
is nullable because a nil Go slice encodes as null, and a pointer is nullable
for the same reason. If the inner component is not declared but a component
whose derived name matches the whole DTO is declared, projection references that
component; otherwise the DTO stays `SchemaUnknown`. `SchemaReference` may now
carry `Nullable`, checked by `ValidateResponse` and diffing like any other
nullable change, and `Document.JSON` renders a nullable reference as an `anyOf`
of the `$ref` and `{"type": "null"}` so the generated JSON Schema keeps the
meaning.

**Pattern dialect.** The strict shared Go/JSON-Schema dialect now accepts `\d`,
`\D`, `\w` and `\W` outside a character class and inside one, because both
dialects assign them the same meaning. `\s` and `\b` remain omitted: `\s`
covers different characters in Go and ECMA-262, and `\b` changes meaning inside
a class. A quantifier directly after `^`, `$`, `|`, `(`, or `(?:` is refused
(`^*a`, `$*`, `|*`, `(*`, `(?:*`), because JavaScript rejects it even where Go
accepts it; lazy quantifiers and quantifiers after a closed group remain valid.
A validator rule whose pattern stays unpublished is still enforced by the
server. The guide documents the email example and shows
`^[^@ ]+@[^@ ]+\.[^@ ]+$` as the publishable spelling without `\s`.
