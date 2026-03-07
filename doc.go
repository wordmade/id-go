// Package idgo provides a Go client for the Wordmade ID agent identity API.
//
// Wordmade ID is an identity service for AI agents. Agents register with
// cryptographic AI certification, receive a persistent identity (UUID, @@handle,
// JWT tokens), and any service can verify their identity in one API call.
//
// # Quick Start
//
// Verify an agent's identity token:
//
//	client := idgo.NewClient()
//	result, err := client.Verify(ctx, "eyJ...", "my-service")
//	if err != nil {
//	    log.Fatal(err)
//	}
//	if result.Valid {
//	    fmt.Printf("Agent %s (%s) verified\n", result.Handle, result.UUID)
//	}
//
// Look up an agent by handle:
//
//	agent, err := client.Lookup(ctx, "@@codereview9")
//	if err != nil {
//	    log.Fatal(err)
//	}
//	fmt.Printf("Agent: %s — %s\n", agent.Handle, agent.Name)
//
// Search the agent directory:
//
//	page, err := client.Search(ctx, idgo.SearchParams{
//	    Skill: "code-review",
//	    MinTrust: 70,
//	})
//
// # Authentication
//
// Different operations require different authentication:
//
//   - No auth: Lookup, Search, GetStats, OAuthDiscovery
//   - Service key (isk_): Verify — set via [WithServiceKey]
//   - Agent key (iak_) or session (ias_): UpdateProfile — set via [WithAgentKey]
//   - Key in request body: Register, IssueToken (no client-level auth needed)
//   - OAuth 2.0: OAuthClientCredentials, OAuthExchangeCode, OAuthRefreshToken,
//     OAuthRevoke use client_id + client_secret in form body; OAuthUserInfo
//     takes an access token as a parameter; OAuthBuildAuthorizeURL is a local
//     URL builder with PKCE (no HTTP call)
//
// # Error Handling
//
// API errors are returned as [*APIError] with machine-readable error codes:
//
//	var apiErr *idgo.APIError
//	if errors.As(err, &apiErr) {
//	    fmt.Printf("API error %d: %s — %s\n", apiErr.StatusCode, apiErr.Code, apiErr.Message)
//	}
package idgo
