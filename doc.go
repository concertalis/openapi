// Package openapi generates and compares OpenAPI 3.1.0 contracts.
//
// A Registry — the metadata, operations and named schemas a runner already
// holds — is projected into an ordered Document, and http route descriptors
// adapt into the same vocabulary without becoming the document model. JSON
// output is ordered through jsonetto, Diff classifies breaking changes, and
// Document.ValidateResponse checks one observed JSON response against its
// declared schema.
//
// The public contract is recorded in docs/adr/0001-public-contract.md.
package openapi
