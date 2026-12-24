# Glossary

## Route descriptor

The plain values a router publishes for one route — method, pattern, handler symbol, DTO names, statuses and auth — which this module projects onto an operation.

## Operation

One method and path in the document, carrying its identifier, parameters, request and response media types, security requirements and deprecation flag.

## Operation ID

The stable identifier a generated client uses as a method name, matching a restricted pattern and treated as breaking when it changes on a matched route.

## Component

A named schema held once in the document and referenced by `$ref`, shared by requests and responses and therefore compared with the stricter request rules.

## Component name

The document key for a component. `RequestComponent` and `ResponseComponent` derive it from the Go type name with one deterministic function, and descriptor DTO names are normalized with the same function. Already-valid names stay unchanged; slice, pointer and generic syntax is rewritten. Two different Go types that derive one name are a collision error, including two packages with the same last name.

## Schema

The JSON Schema 2020-12 subset this module emits: object, array, five scalar kinds, a component reference, and an explicit unknown marker.

## Schema collision

Two components claiming the same name, or a reference that resolves to no declared component, which validation rejects before a document is published.

## Compatibility

The verdict the diff returns for two documents: compatible when every change is additive for an existing client, breaking otherwise.

## Breaking change

A change that breaks an existing client, such as a removed operation, a renamed operation ID, a new required parameter or a removed response status.

## Response conformance

The check that one observed response body matches the schema the document declares for its operation and status, which proves a single response rather than every possible one.

## Unknown schema

The marker that says a value was not described, used when a descriptor carries no schema shape, never as a claim that the value is safe.

## Request component

A component built by `RequestComponent` from a request DTO Go type and its validator metadata, excluding fields read from the path, query, headers or uploads, with enforceable rules translated into schema keywords. Slice, pointer and generic DTO types are supported, and a list DTO projects to a nullable array whose items reference the declared element component when one exists.

## Schema keyword

One of the scalar constraints `minLength`, `maxLength`, `pattern`, `minimum` and `maximum`, rendered in the document and checked by response validation and compatibility diffing. A `pattern` is published only when Go and JSON Schema read it the same way: `\d`, `\D`, `\w` and `\W` are shared, while `\s`, `\b` and quantifiers directly after an anchor or an empty branch are not published.
