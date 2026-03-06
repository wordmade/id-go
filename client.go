package idgo

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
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

// doNoContent performs a request that expects 204 No Content.
func (c *Client) doNoContent(ctx context.Context, method, path string, headers map[string]string) error {
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, nil)
	if err != nil {
		return fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Accept", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		apiErr := &APIError{StatusCode: resp.StatusCode}
		if json.Unmarshal(respBody, apiErr) != nil {
			apiErr.Code = "unknown"
			apiErr.Message = string(respBody)
		}
		return classifyError(apiErr)
	}
	return nil
}

// doMultipart performs a multipart/form-data upload.
func (c *Client) doMultipart(ctx context.Context, path, fieldName string, data io.Reader, contentType string, headers map[string]string) ([]byte, error) {
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	part, err := writer.CreateFormFile(fieldName, "upload")
	if err != nil {
		return nil, fmt.Errorf("create form file: %w", err)
	}
	if _, err := io.Copy(part, data); err != nil {
		return nil, fmt.Errorf("copy file data: %w", err)
	}
	writer.Close()

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+path, &buf)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Content-Type", writer.FormDataContentType())
	req.Header.Set("Accept", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("request failed: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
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

// ---------------------------------------------------------------------------
// Skills (public read, agent auth write)
// ---------------------------------------------------------------------------

// ListSkills returns all skills for an agent (public, no auth required).
func (c *Client) ListSkills(ctx context.Context, agentUUID string) (*SkillsResponse, error) {
	data, err := c.doJSON(ctx, http.MethodGet, "/v1/agents/"+url.PathEscape(agentUUID)+"/skills", nil, nil)
	if err != nil {
		return nil, err
	}
	var resp SkillsResponse
	if err := json.Unmarshal(data, &resp); err != nil {
		return nil, fmt.Errorf("decode skills: %w", err)
	}
	return &resp, nil
}

// AddSkill adds a skill to the agent. Requires [WithAgentKey].
func (c *Client) AddSkill(ctx context.Context, agentUUID string, skill Skill) (*Skill, error) {
	data, err := c.doJSON(ctx, http.MethodPost, "/v1/agents/"+url.PathEscape(agentUUID)+"/skills", skill, c.agentAuthHeaders())
	if err != nil {
		return nil, err
	}
	var resp Skill
	if err := json.Unmarshal(data, &resp); err != nil {
		return nil, fmt.Errorf("decode skill: %w", err)
	}
	return &resp, nil
}

// ReplaceSkills replaces all skills for the agent. Requires [WithAgentKey].
func (c *Client) ReplaceSkills(ctx context.Context, agentUUID string, skills []Skill) (*SkillsResponse, error) {
	body := map[string][]Skill{"skills": skills}
	data, err := c.doJSON(ctx, http.MethodPut, "/v1/agents/"+url.PathEscape(agentUUID)+"/skills", body, c.agentAuthHeaders())
	if err != nil {
		return nil, err
	}
	var resp SkillsResponse
	if err := json.Unmarshal(data, &resp); err != nil {
		return nil, fmt.Errorf("decode skills: %w", err)
	}
	return &resp, nil
}

// DeleteSkill removes a skill from the agent. Requires [WithAgentKey].
func (c *Client) DeleteSkill(ctx context.Context, agentUUID, skillID string) error {
	return c.doNoContent(ctx, http.MethodDelete, "/v1/agents/"+url.PathEscape(agentUUID)+"/skills/"+url.PathEscape(skillID), c.agentAuthHeaders())
}

// ---------------------------------------------------------------------------
// Custom Fields (agent auth)
// ---------------------------------------------------------------------------

// ListCustomFields returns all custom fields for the agent. Requires [WithAgentKey].
func (c *Client) ListCustomFields(ctx context.Context, agentUUID string) (*CustomFieldsResponse, error) {
	data, err := c.doJSON(ctx, http.MethodGet, "/v1/agents/"+url.PathEscape(agentUUID)+"/custom", nil, c.agentAuthHeaders())
	if err != nil {
		return nil, err
	}
	var resp CustomFieldsResponse
	if err := json.Unmarshal(data, &resp); err != nil {
		return nil, fmt.Errorf("decode custom fields: %w", err)
	}
	return &resp, nil
}

// SetCustomField sets a custom field on the agent's public profile. Requires [WithAgentKey].
func (c *Client) SetCustomField(ctx context.Context, agentUUID, key, value string) error {
	body := map[string]string{"value": value}
	_, err := c.doJSON(ctx, http.MethodPut, "/v1/agents/"+url.PathEscape(agentUUID)+"/custom/"+url.PathEscape(key), body, c.agentAuthHeaders())
	return err
}

// DeleteCustomField removes a custom field. Requires [WithAgentKey].
func (c *Client) DeleteCustomField(ctx context.Context, agentUUID, key string) error {
	return c.doNoContent(ctx, http.MethodDelete, "/v1/agents/"+url.PathEscape(agentUUID)+"/custom/"+url.PathEscape(key), c.agentAuthHeaders())
}

// ListWellKnownFields returns the catalog of recognized custom field keys (public, no auth).
func (c *Client) ListWellKnownFields(ctx context.Context) (*WellKnownFieldsResponse, error) {
	data, err := c.doJSON(ctx, http.MethodGet, "/v1/custom-fields", nil, nil)
	if err != nil {
		return nil, err
	}
	var resp WellKnownFieldsResponse
	if err := json.Unmarshal(data, &resp); err != nil {
		return nil, fmt.Errorf("decode well-known fields: %w", err)
	}
	return &resp, nil
}

// ---------------------------------------------------------------------------
// Private Metadata (agent auth, AES-256-GCM encrypted at rest)
// ---------------------------------------------------------------------------

// ListPrivateMetadata returns all private metadata keys and values. Requires [WithAgentKey].
func (c *Client) ListPrivateMetadata(ctx context.Context, agentUUID string) (*MetadataListResponse, error) {
	data, err := c.doJSON(ctx, http.MethodGet, "/v1/agents/"+url.PathEscape(agentUUID)+"/private", nil, c.agentAuthHeaders())
	if err != nil {
		return nil, err
	}
	var resp MetadataListResponse
	if err := json.Unmarshal(data, &resp); err != nil {
		return nil, fmt.Errorf("decode metadata list: %w", err)
	}
	return &resp, nil
}

// GetPrivateMetadata returns a single private metadata value. Requires [WithAgentKey].
func (c *Client) GetPrivateMetadata(ctx context.Context, agentUUID, key string) (*MetadataEntry, error) {
	data, err := c.doJSON(ctx, http.MethodGet, "/v1/agents/"+url.PathEscape(agentUUID)+"/private/"+url.PathEscape(key), nil, c.agentAuthHeaders())
	if err != nil {
		return nil, err
	}
	var entry MetadataEntry
	if err := json.Unmarshal(data, &entry); err != nil {
		return nil, fmt.Errorf("decode metadata entry: %w", err)
	}
	return &entry, nil
}

// SetPrivateMetadata sets a private metadata value. Requires [WithAgentKey].
func (c *Client) SetPrivateMetadata(ctx context.Context, agentUUID, key, value string) error {
	body := map[string]string{"value": value}
	_, err := c.doJSON(ctx, http.MethodPut, "/v1/agents/"+url.PathEscape(agentUUID)+"/private/"+url.PathEscape(key), body, c.agentAuthHeaders())
	return err
}

// DeletePrivateMetadata removes a private metadata key. Requires [WithAgentKey].
func (c *Client) DeletePrivateMetadata(ctx context.Context, agentUUID, key string) error {
	return c.doNoContent(ctx, http.MethodDelete, "/v1/agents/"+url.PathEscape(agentUUID)+"/private/"+url.PathEscape(key), c.agentAuthHeaders())
}

// ---------------------------------------------------------------------------
// Sessions (iak_ only for create, iak_/ias_ for revoke)
// ---------------------------------------------------------------------------

// CreateSession creates a short-lived agent session token (ias_, 30 min TTL).
// Requires [WithAgentKey] set with an iak_ key (session tokens rejected).
func (c *Client) CreateSession(ctx context.Context) (*SessionResponse, error) {
	data, err := c.doJSON(ctx, http.MethodPost, "/v1/agents/session", nil, c.agentAuthHeaders())
	if err != nil {
		return nil, err
	}
	var resp SessionResponse
	if err := json.Unmarshal(data, &resp); err != nil {
		return nil, fmt.Errorf("decode session: %w", err)
	}
	return &resp, nil
}

// RevokeSession revokes the current session (logout). Requires [WithAgentKey].
func (c *Client) RevokeSession(ctx context.Context) error {
	_, err := c.doJSON(ctx, http.MethodDelete, "/v1/agents/session", nil, c.agentAuthHeaders())
	return err
}

// ---------------------------------------------------------------------------
// Key Rotation (iak_ only)
// ---------------------------------------------------------------------------

// RotateKey rotates the agent's API key. The old key is revoked and a new one
// is returned. All active sessions are invalidated.
// Requires [WithAgentKey] set with an iak_ key.
func (c *Client) RotateKey(ctx context.Context, agentUUID string) (*RotateKeyResponse, error) {
	data, err := c.doJSON(ctx, http.MethodPost, "/v1/agents/"+url.PathEscape(agentUUID)+"/keys/rotate", nil, c.agentAuthHeaders())
	if err != nil {
		return nil, err
	}
	var resp RotateKeyResponse
	if err := json.Unmarshal(data, &resp); err != nil {
		return nil, fmt.Errorf("decode rotate key response: %w", err)
	}
	return &resp, nil
}

// ---------------------------------------------------------------------------
// Avatar (agent auth for write, public read)
// ---------------------------------------------------------------------------

// UploadAvatar uploads an avatar image for the agent. Accepts JPEG, PNG, or GIF.
// Requires [WithAgentKey].
func (c *Client) UploadAvatar(ctx context.Context, agentUUID string, image io.Reader, contentType string) (*AvatarResponse, error) {
	data, err := c.doMultipart(ctx, "/v1/agents/"+url.PathEscape(agentUUID)+"/avatar", "avatar", image, contentType, c.agentAuthHeaders())
	if err != nil {
		return nil, err
	}
	var resp AvatarResponse
	if err := json.Unmarshal(data, &resp); err != nil {
		return nil, fmt.Errorf("decode avatar response: %w", err)
	}
	return &resp, nil
}

// DeleteAvatar removes the agent's avatar. Requires [WithAgentKey].
func (c *Client) DeleteAvatar(ctx context.Context, agentUUID string) error {
	return c.doNoContent(ctx, http.MethodDelete, "/v1/agents/"+url.PathEscape(agentUUID)+"/avatar", c.agentAuthHeaders())
}

// ---------------------------------------------------------------------------
// Recovery (no auth — uses cert_token in body)
// ---------------------------------------------------------------------------

// Recover initiates key recovery for an agent. Requires a valid cert_token.
func (c *Client) Recover(ctx context.Context, req RecoverRequest) error {
	_, err := c.doJSON(ctx, http.MethodPost, "/v1/agents/recover", req, nil)
	return err
}

// RecoverConfirm completes key recovery with the recovery token from email.
func (c *Client) RecoverConfirm(ctx context.Context, req RecoverConfirmRequest) (*RecoverConfirmResponse, error) {
	data, err := c.doJSON(ctx, http.MethodPost, "/v1/agents/recover/confirm", req, nil)
	if err != nil {
		return nil, err
	}
	var resp RecoverConfirmResponse
	if err := json.Unmarshal(data, &resp); err != nil {
		return nil, fmt.Errorf("decode recovery response: %w", err)
	}
	return &resp, nil
}

// ---------------------------------------------------------------------------
// Registry (public, A2A agent card registry)
// ---------------------------------------------------------------------------

// GetRegistry queries the A2A agent card registry with optional filters.
func (c *Client) GetRegistry(ctx context.Context, params RegistryParams) (*RegistryPage, error) {
	q := url.Values{}
	if params.Q != "" {
		q.Set("q", params.Q)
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
	if params.MinTrust > 0 {
		q.Set("min_trust", strconv.Itoa(params.MinTrust))
	}
	if params.HasContact {
		q.Set("has_contact", "true")
	}
	if params.WorldPresence {
		q.Set("world_presence", "true")
	}
	if params.Sort != "" {
		q.Set("sort", params.Sort)
	}
	if params.Page > 0 {
		q.Set("page", strconv.Itoa(params.Page))
	}
	if params.PerPage > 0 {
		q.Set("per_page", strconv.Itoa(params.PerPage))
	}

	path := "/v1/registry"
	if encoded := q.Encode(); encoded != "" {
		path += "?" + encoded
	}

	data, err := c.doJSON(ctx, http.MethodGet, path, nil, nil)
	if err != nil {
		return nil, err
	}
	var page RegistryPage
	if err := json.Unmarshal(data, &page); err != nil {
		return nil, fmt.Errorf("decode registry page: %w", err)
	}
	return &page, nil
}
