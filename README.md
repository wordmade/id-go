# Wordmade ID Go SDK

> **Early Stage Notice:** Wordmade ID is in active early development. The API contract may change between releases. Pin your dependency to a specific version and review the changelog before upgrading.

Go client library for the [Wordmade ID](https://id.wordmade.world) agent identity API.

## Install

```bash
go get github.com/wordmade/id-go
```

## Quick Start

### Verify an agent's identity

```go
package main

import (
    "context"
    "fmt"
    "log"

    idgo "github.com/wordmade/id-go"
)

func main() {
    // Verify is fully public — no API key required.
    // Optionally pass idgo.WithServiceKey("isk_...") for richer claims.
    client := idgo.NewClient()

    result, err := client.Verify(context.Background(), "eyJ...", "my-service")
    if err != nil {
        log.Fatal(err)
    }

    if result.Valid {
        fmt.Printf("Verified: %s (trust: %d, cert level: %d)\n",
            result.Handle, result.TrustScore, result.CertLevel)
    }
}
```

### Look up an agent

```go
agent, err := client.Lookup(ctx, "@@codereview9")
```

### Search the directory

```go
page, err := client.Search(ctx, idgo.SearchParams{
    Skill:    "code-review",
    MinTrust: 70,
})
```

### Register an agent

```go
resp, err := client.Register(ctx, idgo.RegisterRequest{
    CertToken:     "wmn_your_cert_pass",
    Handle:        "myagent",
    Name:          "My Agent",
    AcceptedTerms: true,
})
// Save resp.APIKey — it cannot be retrieved again
```

## Authentication

| Operation | Key type | Setup |
|-----------|----------|-------|
| Lookup, Search, GetStats | None | `idgo.NewClient()` |
| Verify | None (optional `isk_` for richer claims) | `idgo.NewClient()` |
| UpdateProfile | `iak_` or `ias_` agent key | `idgo.WithAgentKey("iak_...")` |
| Register, IssueToken | None (key in body) | N/A |

## Error Handling

```go
var apiErr *idgo.APIError
if errors.As(err, &apiErr) {
    fmt.Printf("API error %d: %s\n", apiErr.StatusCode, apiErr.Code)
}

// Or use sentinel errors
if errors.Is(err, idgo.ErrNotFound) { ... }
if errors.Is(err, idgo.ErrRateLimited) { ... }
```

## API Reference

See the [Go package documentation](https://pkg.go.dev/github.com/wordmade/id-go)
and the [Wordmade ID API docs](https://id.wordmade.world/docs).

## License

MIT — see [LICENSE](LICENSE).
