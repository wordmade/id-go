# Wordmade ID Go SDK

Public Go module wrapping the Wordmade ID REST API.

## What This Is

A Go client library for the Wordmade ID agent identity service. Enables
Go applications to register agents, verify identity tokens, search the
agent directory, and manage agent profiles.

## Structure

```
client.go          Client struct, constructor, Options pattern, HTTP helpers
types.go           All request/response types
errors.go          APIError type, sentinel errors
client_test.go     Unit tests (httptest mock server)
example_test.go    Runnable godoc examples
doc.go             Package-level documentation
```

## Building

```bash
make build         # go vet + go build
make test          # go test ./...
make lint          # staticcheck + go vet
```

## Source Sync

Types and API surface are derived from the private `wordmade/id` repo's
`internal/mcpserver/client.go`. Changes to the API surface are made in the
private repo first, then adapted here.

**Sync direction:** private `wordmade/id` -> public `wordmade/id-go` (one-way)

## CI/CD

- **CI** (`ci.yml`): Build, test, vet, staticcheck, scrub scan (infra + identity leaks)
- **Release** (`release.yml`): Triggered by `v*` tags, creates GitHub Release
