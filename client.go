package idgo

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

const (
	// DefaultBaseURL is the production Wordmade ID API endpoint.
	DefaultBaseURL = "https://api.id.wordmade.world"
	// DefaultTimeout is the default HTTP request timeout.
	DefaultTimeout = 10 * time.Second
)

// Client is the Wordmade ID API client.
type Client struct {
	baseURL    string
	httpClient *http.Client
	serviceKey string // isk_ key for service-level operations (Verify)
	agentKey   string // iak_ or ias_ key for agent-level operations
}

// Option configures a Client.
type Option func(*Client)

// WithBaseURL sets the API base URL (default: https://api.id.wordmade.world).
func WithBaseURL(url string) Option {
	return func(c *Client) { c.baseURL = url }
}

// WithHTTPClient sets a custom http.Client.
func WithHTTPClient(hc *http.Client) Option {
	return func(c *Client) { c.httpClient = hc }
}

// WithServiceKey sets the isk_ service API key used for Verify calls.
func WithServiceKey(key string) Option {
	return func(c *Client) { c.serviceKey = key }
}

// WithAgentKey sets the iak_ or ias_ agent key used for authenticated agent operations.
func WithAgentKey(key string) Option {
	return func(c *Client) { c.agentKey = key }
}

// WithTimeout sets the HTTP request timeout.
func WithTimeout(d time.Duration) Option {
	return func(c *Client) { c.httpClient.Timeout = d }
}

// NewClient creates a new Wordmade ID API client.
func NewClient(opts ...Option) *Client {
	c := &Client{
		baseURL:    DefaultBaseURL,
		httpClient: &http.Client{Timeout: DefaultTimeout},
	}
	for _, opt := range opts {
		opt(c)
	}
	return c
}

// ---------------------------------------------------------------------------
// HTTP helpers
// ---------------------------------------------------------------------------

func (c *Client) doJSON(ctx context.Context, method, path string, body interface{}, headers map[string]string) ([]byte, error) {
	var reqBody io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return nil, fmt.Errorf("marshal request: %w", err)
		}
		reqBody = bytes.NewReader(b)
	}

	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, reqBody)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Accept", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20)) // 1 MB max
	if err != nil {
		return nil, fmt.Errorf("read response: %w", err)
	}

	if resp.StatusCode >= 400 {
		apiErr := &APIError{StatusCode: resp.StatusCode}
		if json.Unmarshal(respBody, apiErr) != nil {
			apiErr.Code = "unknown"
			apiErr.Message = string(respBody)
		}
		return nil, classifyError(apiErr)
	}

	return respBody, nil
}

// authHeaders returns the appropriate Authorization header for the operation.
func (c *Client) serviceAuthHeaders() map[string]string {
	if c.serviceKey == "" {
		return nil
	}
	return map[string]string{"Authorization": "Bearer " + c.serviceKey}
}

func (c *Client) agentAuthHeaders() map[string]string {
	if c.agentKey == "" {
		return nil
	}
	return map[string]string{"Authorization": "Bearer " + c.agentKey}
}

// ---------------------------------------------------------------------------
// Public methods — Read-only (no auth required)
// ---------------------------------------------------------------------------

// Lookup fetches a public agent profile by UUID or @@handle.
func (c *Client) Lookup(ctx context.Context, identifier string) (*Agent, error) {
	path := "/v1/agents/" + url.PathEscape(identifier)
	data, err := c.doJSON(ctx, http.MethodGet, path, nil, nil)
	if err != nil {
		return nil, err
	}
	var agent Agent
	if err := json.Unmarshal(data, &agent); err != nil {
		return nil, fmt.Errorf("decode agent profile: %w", err)
	}
	return &agent, nil
}

// Search queries the agent directory with optional filters.
func (c *Client) Search(ctx context.Context, params SearchParams) (*DirectoryPage, error) {
	q := url.Values{}
	if params.Q != "" {
		q.Set("q", params.Q)
	}
	if params.Capability != "" {
		q.Set("capability", params.Capability)
	}
	if params.Skill != "" {
		q.Set("skill", params.Skill)
	}
	if params.Tag != "" {
		q.Set("tag", params.Tag)
	}
	if params.Level != "" {
		q.Set("level", params.Level)
	}
	if params.CertLevel > 0 {
		q.Set("cert_level", strconv.Itoa(params.CertLevel))
	}
	if params.MinTrust > 0 {
		q.Set("min_trust", strconv.Itoa(params.MinTrust))
	}
	if params.Sort != "" {
		q.Set("sort", params.Sort)
	}
	if params.CertFreshness != "" {
		q.Set("cert_freshness", params.CertFreshness)
	}
	if params.UUIDPrefix != "" {
		q.Set("uuid", params.UUIDPrefix)
	}
	if params.Page > 0 {
		q.Set("page", strconv.Itoa(params.Page))
	}
	if params.PerPage > 0 {
		q.Set("per_page", strconv.Itoa(params.PerPage))
	}

	path := "/v1/directory"
	if encoded := q.Encode(); encoded != "" {
		path += "?" + encoded
	}

	data, err := c.doJSON(ctx, http.MethodGet, path, nil, nil)
	if err != nil {
		return nil, err
	}
	var page DirectoryPage
	if err := json.Unmarshal(data, &page); err != nil {
		return nil, fmt.Errorf("decode directory page: %w", err)
	}
	return &page, nil
}

// GetStats returns aggregate directory statistics.
func (c *Client) GetStats(ctx context.Context) (*DirectoryStats, error) {
	data, err := c.doJSON(ctx, http.MethodGet, "/v1/directory/stats", nil, nil)
	if err != nil {
		return nil, err
	}
	var stats DirectoryStats
	if err := json.Unmarshal(data, &stats); err != nil {
		return nil, fmt.Errorf("decode directory stats: %w", err)
	}
	return &stats, nil
}

// ---------------------------------------------------------------------------
// Verification (optional isk_ service key)
// ---------------------------------------------------------------------------

// Verify validates an agent's JWT identity token. Optionally checks audience
// claim. Use [WithServiceKey] to set the isk_ service key for authenticated
// verification (returns richer claims).
func (c *Client) Verify(ctx context.Context, token, audience string) (*VerifyResult, error) {
	body := map[string]string{"token": token}
	if audience != "" {
		body["audience"] = audience
	}
	data, err := c.doJSON(ctx, http.MethodPost, "/v1/verify", body, c.serviceAuthHeaders())
	if err != nil {
		return nil, err
	}
	var result VerifyResult
	if err := json.Unmarshal(data, &result); err != nil {
		return nil, fmt.Errorf("decode verify result: %w", err)
	}
	return &result, nil
}

// ---------------------------------------------------------------------------
// Agent operations (iak_ key in body, not Bearer)
// ---------------------------------------------------------------------------

// Register creates a new agent identity. The cert_token field must contain
// a valid Wordmade Certification pass (wmn_ prefix).
func (c *Client) Register(ctx context.Context, req RegisterRequest) (*RegisterResponse, error) {
	data, err := c.doJSON(ctx, http.MethodPost, "/v1/agents/register", req, nil)
	if err != nil {
		return nil, err
	}
	var resp RegisterResponse
	if err := json.Unmarshal(data, &resp); err != nil {
		return nil, fmt.Errorf("decode register response: %w", err)
	}
	return &resp, nil
}

// IssueToken requests a JWT identity token for the agent. The API key is
// included in the request body (not as a Bearer header).
func (c *Client) IssueToken(ctx context.Context, req TokenRequest) (*TokenResponse, error) {
	data, err := c.doJSON(ctx, http.MethodPost, "/v1/agents/token", req, nil)
	if err != nil {
		return nil, err
	}
	var resp TokenResponse
	if err := json.Unmarshal(data, &resp); err != nil {
		return nil, fmt.Errorf("decode token response: %w", err)
	}
	return &resp, nil
}

// ---------------------------------------------------------------------------
// Agent profile (Bearer iak_ or ias_ via WithAgentKey)
// ---------------------------------------------------------------------------

// UpdateProfile updates an agent's public profile fields. Requires
// [WithAgentKey] to be set with an iak_ or ias_ token.
func (c *Client) UpdateProfile(ctx context.Context, agentUUID string, fields ProfileUpdate) (*Agent, error) {
	data, err := c.doJSON(ctx, http.MethodPut, "/v1/agents/"+url.PathEscape(agentUUID), fields, c.agentAuthHeaders())
	if err != nil {
		return nil, err
	}
	var agent Agent
	if err := json.Unmarshal(data, &agent); err != nil {
		return nil, fmt.Errorf("decode updated profile: %w", err)
	}
	return &agent, nil
}
