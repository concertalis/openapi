module github.com/concertalis/openapi

go 1.27

require (
	github.com/concertalis/contracts v0.1.0
	github.com/concertalis/http v0.1.0
	github.com/concertalis/jsonetto v0.1.0
	github.com/concertalis/validator v0.1.0 // indirect
)

// Pre-publication local stand-ins. The umbrella publish tasks replace these
// with the tagged modules; until then the checkouts beside this one are the
// only source of truth.
replace (
	github.com/concertalis/contracts => ../contracts
	github.com/concertalis/http => ../http
	github.com/concertalis/jsonetto => ../jsonetto
	github.com/concertalis/validator => ../validator
)
