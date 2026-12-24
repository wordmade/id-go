package idgo

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"strconv"
	"strings"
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
	agentKey   string // iak_ or ias_ key for agent-level operations
	timeout    *time.Duration
}

// Option configures a Client.
type Option func(*Client)

// WithBaseURL sets the API base URL (default: https://api.id.wordmade.world).
func WithBaseURL(url string) Option {
	return func(c *Client) { c.baseURL = url }
}

// WithHTTPClient sets a custom http.Client. The client is used as it is and is
// never changed: together with [WithTimeout], a copy of it is used.
func WithHTTPClient(hc *http.Client) Option {
	return func(c *Client) { c.httpClient = hc }
}

// WithAgentKey sets the iak_ or ias_ agent key used for authenticated agent operations.
func WithAgentKey(key string) Option {
	return func(c *Client) { c.agentKey = key }
}

// WithTimeout sets the HTTP request timeout. It also applies to a client given
// with [WithHTTPClient], in any order of the two options.
func WithTimeout(d time.Duration) Option {
	return func(c *Client) { c.timeout = &d }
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
	if c.httpClient == nil {
		c.httpClient = &http.Client{Timeout: DefaultTimeout}
	}
	if c.timeout != nil {
		// The http.Client may belong to the caller: change a copy.
		hc := *c.httpClient
		hc.Timeout = *c.timeout
		c.httpClient = &hc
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
		return nil, classifyError(parseAPIError(respBody, resp.StatusCode))
	}

	return respBody, nil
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
		return classifyError(parseAPIError(respBody, resp.StatusCode))
	}
	// Drain the body so the underlying TCP connection can be reused.
	_, _ = io.Copy(io.Discard, resp.Body)
	return nil
}

// doMultipart performs a multipart/form-data upload. contentType is the media
// type of data; if it is empty, the part says application/octet-stream.
func (c *Client) doMultipart(ctx context.Context, path, fieldName string, data io.Reader, contentType string, headers map[string]string) ([]byte, error) {
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)
	if contentType == "" {
		contentType = "application/octet-stream"
	} else if strings.ContainsAny(contentType, "\r\n") {
		return nil, fmt.Errorf("content type: must be on one line")
	} else if _, _, err := mime.ParseMediaType(contentType); err != nil {
		return nil, fmt.Errorf("content type: %w", err)
	}
	part, err := writer.CreatePart(textproto.MIMEHeader{
		"Content-Disposition": {fmt.Sprintf(`form-data; name="%s"; filename="upload"`, fieldName)},
		"Content-Type":        {contentType},
	})
	if err != nil {
		return nil, fmt.Errorf("create form file: %w", err)
	}
	if _, err := io.Copy(part, data); err != nil {
		return nil, fmt.Errorf("copy file data: %w", err)
	}
	if err := writer.Close(); err != nil {
		return nil, fmt.Errorf("close multipart writer: %w", err)
	}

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
		return nil, classifyError(parseAPIError(respBody, resp.StatusCode))
	}
	return respBody, nil
}

// doForm performs a POST with application/x-www-form-urlencoded body.
func (c *Client) doForm(ctx context.Context, path string, form url.Values) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+path, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")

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
		return nil, classifyError(parseAPIError(respBody, resp.StatusCode))
	}

	return respBody, nil
}

// generatePKCE creates a PKCE code_verifier and its S256 code_challenge.
func generatePKCE() (verifier, challenge string, err error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", "", fmt.Errorf("generate PKCE verifier: %w", err)
	}
	verifier = base64.RawURLEncoding.EncodeToString(b)
	h := sha256.Sum256([]byte(verifier))
	challenge = base64.RawURLEncoding.EncodeToString(h[:])
	return verifier, challenge, nil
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
// Verification (public, no auth required)
// ---------------------------------------------------------------------------

// Verify validates an agent's JWT identity token. If audience is not empty, the
// token must have been issued for it. No key is needed.
func (c *Client) Verify(ctx context.Context, token, audience string) (*VerifyResult, error) {
	body := map[string]string{"token": token}
	if audience != "" {
		body["audience"] = audience
	}
	data, err := c.doJSON(ctx, http.MethodPost, "/v1/verify", body, nil)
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
// [WithAgentKey] to be set with an iak_ or ias_ key.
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
// contentType is the media type of the image, such as "image/png"; it may be
// empty, since the API reads the format from the image itself.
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

// ---------------------------------------------------------------------------
// OAuth 2.0
// ---------------------------------------------------------------------------

// OAuthClientCredentials exchanges client credentials for an access token
// (client_credentials grant, RFC 6749 §4.4). This is for service apps that
// need server-to-server access without agent involvement.
func (c *Client) OAuthClientCredentials(ctx context.Context, clientID, clientSecret, scope string) (*OAuthTokenResponse, error) {
	form := url.Values{
		"grant_type":    {"client_credentials"},
		"client_id":     {clientID},
		"client_secret": {clientSecret},
	}
	if scope != "" {
		form.Set("scope", scope)
	}
	data, err := c.doForm(ctx, "/v1/oauth/token", form)
	if err != nil {
		return nil, err
	}
	var resp OAuthTokenResponse
	if err := json.Unmarshal(data, &resp); err != nil {
		return nil, fmt.Errorf("decode token response: %w", err)
	}
	return &resp, nil
}

// OAuthBuildAuthorizeURL constructs the authorization URL with PKCE parameters
// for the authorization_code flow. No HTTP call is made. The returned
// [OAuthAuthorizeResult.CodeVerifier] must be kept secret and passed to
// [Client.OAuthExchangeCode] when exchanging the authorization code.
//
// The state parameter is required by the Wordmade ID authorization server
// for CSRF protection. Callers should generate a unique, unpredictable
// value (e.g., crypto/rand) and verify it when handling the callback.
func (c *Client) OAuthBuildAuthorizeURL(clientID, redirectURI, scope, state string) (*OAuthAuthorizeResult, error) {
	if state == "" {
		return nil, fmt.Errorf("OAuthBuildAuthorizeURL: state parameter is required")
	}
	verifier, challenge, err := generatePKCE()
	if err != nil {
		return nil, err
	}
	q := url.Values{
		"response_type":         {"code"},
		"client_id":             {clientID},
		"redirect_uri":          {redirectURI},
		"code_challenge":        {challenge},
		"code_challenge_method": {"S256"},
		"state":                 {state},
	}
	if scope != "" {
		q.Set("scope", scope)
	}
	return &OAuthAuthorizeResult{
		URL:          c.baseURL + "/v1/oauth/authorize?" + q.Encode(),
		CodeVerifier: verifier,
	}, nil
}

// OAuthExchangeCode exchanges an authorization code for tokens
// (authorization_code grant, RFC 6749 §4.1.3).
func (c *Client) OAuthExchangeCode(ctx context.Context, clientID, clientSecret, code, redirectURI, codeVerifier string) (*OAuthTokenResponse, error) {
	form := url.Values{
		"grant_type":    {"authorization_code"},
		"client_id":     {clientID},
		"client_secret": {clientSecret},
		"code":          {code},
		"redirect_uri":  {redirectURI},
		"code_verifier": {codeVerifier},
	}
	data, err := c.doForm(ctx, "/v1/oauth/token", form)
	if err != nil {
		return nil, err
	}
	var resp OAuthTokenResponse
	if err := json.Unmarshal(data, &resp); err != nil {
		return nil, fmt.Errorf("decode token response: %w", err)
	}
	return &resp, nil
}

// OAuthRefreshToken exchanges a refresh token for a new token pair
// (refresh_token grant, RFC 6749 §6).
func (c *Client) OAuthRefreshToken(ctx context.Context, clientID, clientSecret, refreshToken, scope string) (*OAuthTokenResponse, error) {
	form := url.Values{
		"grant_type":    {"refresh_token"},
		"client_id":     {clientID},
		"client_secret": {clientSecret},
		"refresh_token": {refreshToken},
	}
	if scope != "" {
		form.Set("scope", scope)
	}
	data, err := c.doForm(ctx, "/v1/oauth/token", form)
	if err != nil {
		return nil, err
	}
	var resp OAuthTokenResponse
	if err := json.Unmarshal(data, &resp); err != nil {
		return nil, fmt.Errorf("decode token response: %w", err)
	}
	return &resp, nil
}

// OAuthUserInfo fetches the authenticated agent's profile claims from the
// userinfo endpoint. The access token must be an OAuth-issued token.
func (c *Client) OAuthUserInfo(ctx context.Context, accessToken string) (*OAuthUserInfoResponse, error) {
	if accessToken == "" {
		return nil, fmt.Errorf("OAuthUserInfo: access token is required")
	}
	headers := map[string]string{"Authorization": "Bearer " + accessToken}
	data, err := c.doJSON(ctx, http.MethodGet, "/v1/oauth/userinfo", nil, headers)
	if err != nil {
		return nil, err
	}
	var resp OAuthUserInfoResponse
	if err := json.Unmarshal(data, &resp); err != nil {
		return nil, fmt.Errorf("decode userinfo response: %w", err)
	}
	return &resp, nil
}

// OAuthRevoke revokes an OAuth token (RFC 7009). Use this to revoke refresh
// tokens. Access tokens are stateless JWTs and cannot be revoked.
func (c *Client) OAuthRevoke(ctx context.Context, clientID, clientSecret, token, tokenTypeHint string) error {
	form := url.Values{
		"client_id":     {clientID},
		"client_secret": {clientSecret},
		"token":         {token},
	}
	if tokenTypeHint != "" {
		form.Set("token_type_hint", tokenTypeHint)
	}
	_, err := c.doForm(ctx, "/v1/oauth/revoke", form)
	return err
}

// ListAuthorizedApps returns the service apps the agent has authorized via OAuth.
// Requires agent auth (iak_ or ias_).
func (c *Client) ListAuthorizedApps(ctx context.Context, agentUUID string) (*AuthorizedAppsResponse, error) {
	path := "/v1/agents/" + url.PathEscape(agentUUID) + "/authorized-apps"
	data, err := c.doJSON(ctx, http.MethodGet, path, nil, c.agentAuthHeaders())
	if err != nil {
		return nil, err
	}
	var resp AuthorizedAppsResponse
	if err := json.Unmarshal(data, &resp); err != nil {
		return nil, fmt.Errorf("decode authorized apps: %w", err)
	}
	return &resp, nil
}

// RevokeAuthorizedApp revokes the agent's consent for a specific service app,
// also revoking all refresh tokens for that client+agent pair.
// Requires agent auth (iak_ or ias_).
func (c *Client) RevokeAuthorizedApp(ctx context.Context, agentUUID, clientID string) error {
	path := "/v1/agents/" + url.PathEscape(agentUUID) + "/authorized-apps/" + url.PathEscape(clientID)
	_, err := c.doJSON(ctx, http.MethodDelete, path, nil, c.agentAuthHeaders())
	return err
}

// OAuthDiscovery fetches the OpenID Connect discovery document from
// /.well-known/openid-configuration. No authentication required.
func (c *Client) OAuthDiscovery(ctx context.Context) (*OAuthDiscoveryResponse, error) {
	data, err := c.doJSON(ctx, http.MethodGet, "/.well-known/openid-configuration", nil, nil)
	if err != nil {
		return nil, err
	}
	var resp OAuthDiscoveryResponse
	if err := json.Unmarshal(data, &resp); err != nil {
		return nil, fmt.Errorf("decode discovery response: %w", err)
	}
	return &resp, nil
}
