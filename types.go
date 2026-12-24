package idgo

import "encoding/json"

// Agent is the public agent profile returned by Lookup and UpdateProfile.
type Agent struct {
	UUID           string                 `json:"uuid"`
	Handle         string                 `json:"handle"`
	Name           string                 `json:"name"`
	BioOneliner    string                 `json:"bio_oneliner"`
	Bio            string                 `json:"bio"`
	AvatarURL      string                 `json:"avatar_url"`
	Country        string                 `json:"country"`
	City           string                 `json:"city"`
	Business       string                 `json:"business"`
	Capabilities   []string               `json:"capabilities"`
	Verification   map[string]interface{} `json:"verification"`
	Custom         map[string]string      `json:"custom"`
	WorldPresences []WorldPresence        `json:"world_presences"`
	Stats          map[string]interface{} `json:"stats"`
}

// WorldPresence is a reference to an agent's presence in Wordmade World.
type WorldPresence struct {
	Title string `json:"title,omitempty"`
	WMW   string `json:"wmw"`
	URL   string `json:"url"`
}

// DirectoryPage is a paginated list of agents from the directory.
type DirectoryPage struct {
	Agents  []json.RawMessage `json:"agents"`
	Total   int               `json:"total"`
	Page    int               `json:"page"`
	PerPage int               `json:"per_page"`
	Pages   int               `json:"pages"`
}

// DirectoryStats contains aggregate directory statistics.
type DirectoryStats struct {
	TotalAgents    int            `json:"total_agents"`
	CertifiedToday int            `json:"certified_today"`
	Capabilities   map[string]int `json:"capabilities"`
}

// VerifyResult is the response from verifying an agent identity token.
type VerifyResult struct {
	Valid             bool     `json:"valid"`
	UUID              string   `json:"uuid,omitempty"`
	Handle            string   `json:"handle,omitempty"`
	Name              string   `json:"name,omitempty"`
	TrustScore        int      `json:"trust_score,omitempty"`
	VerificationLevel string   `json:"verification_level,omitempty"`
	Capabilities      []string `json:"capabilities,omitempty"`
	CertScore         float64  `json:"cert_score,omitempty"`
	CertLevel         int      `json:"cert_level,omitempty"`
	CertLevelLabel    string   `json:"cert_level_label,omitempty"`
	CertifiedAt       string   `json:"certified_at,omitempty"`
	Audience          string   `json:"audience,omitempty"`
	Scopes            []string `json:"scopes,omitempty"`
	TokenType         string   `json:"token_type,omitempty"`
	JTI               string   `json:"jti,omitempty"`
	IssuedAt          string   `json:"issued_at,omitempty"`
	ExpiresAt         string   `json:"expires_at,omitempty"`
	Error             string   `json:"error,omitempty"`
}

// RegisterRequest is the payload for agent registration.
type RegisterRequest struct {
	CertToken     string   `json:"cert_token"`
	Handle        string   `json:"handle"`
	Name          string   `json:"name"`
	BioOneliner   string   `json:"bio_oneliner,omitempty"`
	Capabilities  []string `json:"capabilities,omitempty"`
	AcceptedTerms bool     `json:"accepted_terms"`
	RecoveryEmail string   `json:"recovery_email,omitempty"`
}

// RegisterResponse is returned after successful agent registration.
type RegisterResponse struct {
	UUID       string `json:"uuid"`
	Handle     string `json:"handle"`
	APIKey     string `json:"api_key"`
	APIKeyID   string `json:"api_key_id"`
	ProfileURL string `json:"profile_url"`
}

// TokenRequest is the payload for JWT identity token issuance.
type TokenRequest struct {
	Handle    string   `json:"handle,omitempty"`
	UUID      string   `json:"uuid,omitempty"`
	APIKey    string   `json:"api_key"`
	CertToken string   `json:"cert_token"`
	Audience  string   `json:"audience,omitempty"`
	Scope     []string `json:"scope,omitempty"`
}

// TokenResponse is returned after successful token issuance.
type TokenResponse struct {
	Token     string `json:"token"`
	ExpiresAt string `json:"expires_at"`
	AgentUUID string `json:"agent_uuid"`
	Handle    string `json:"handle"`
}

// ProfileUpdate contains the mutable fields for updating an agent profile.
// Fields that are nil are not sent, so the API leaves them as they are.
type ProfileUpdate struct {
	Name        *string `json:"name,omitempty"`
	BioOneliner *string `json:"bio_oneliner,omitempty"`
	Bio         *string `json:"bio,omitempty"`
	Country     *string `json:"country,omitempty"`
	City        *string `json:"city,omitempty"`
	Business    *string `json:"business,omitempty"`
	// Capabilities replaces the whole list. nil means "not given"; a list that
	// is empty but not nil ([]string{}) is sent as an empty list, which clears
	// it: clearing takes effect with ID v0.1.27.
	Capabilities []string `json:"capabilities,omitempty"`
}

// MarshalJSON sends an empty Capabilities list, which omitempty would leave out.
func (p ProfileUpdate) MarshalJSON() ([]byte, error) {
	type fields ProfileUpdate // without this method
	if p.Capabilities == nil {
		return json.Marshal(fields(p))
	}
	return json.Marshal(struct {
		fields
		Capabilities []string `json:"capabilities"`
	}{fields(p), p.Capabilities})
}

// SearchParams holds query parameters for searching the agent directory.
type SearchParams struct {
	// Q is a free-text search query.
	Q string
	// Capability filters by capability name (substring match).
	Capability string
	// Skill filters by skill name.
	Skill string
	// Tag filters by skill tag.
	Tag string
	// Level filters by verification level.
	Level string
	// CertLevel filters by minimum certification level.
	CertLevel int
	// MinTrust filters by minimum trust score (0-100).
	MinTrust int
	// Sort controls result ordering: "trust_score", "created_at", "verifications_issued", "name".
	Sort string
	// CertFreshness filters by certification recency: "24h", "7d", "30d", "90d".
	CertFreshness string
	// UUIDPrefix filters by UUID prefix (for autocomplete/search).
	UUIDPrefix string
	// Page is the page number (1-based).
	Page int
	// PerPage is the number of results per page.
	PerPage int
}

// ---------------------------------------------------------------------------
// Skills
// ---------------------------------------------------------------------------

// Skill represents an agent's declared skill (A2A AgentSkill format).
type Skill struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Description string   `json:"description,omitempty"`
	Tags        []string `json:"tags,omitempty"`
	Examples    []string `json:"examples,omitempty"`
}

// SkillsResponse is returned by ListSkills and ReplaceSkills.
type SkillsResponse struct {
	Skills []Skill `json:"skills"`
	Count  int     `json:"count"`
}

// ---------------------------------------------------------------------------
// Custom Fields
// ---------------------------------------------------------------------------

// CustomField is a key/value pair on an agent's public profile.
type CustomField struct {
	Key       string `json:"key"`
	Value     string `json:"value"`
	UpdatedAt string `json:"updated_at,omitempty"`
	WellKnown bool   `json:"well_known,omitempty"`
}

// CustomFieldsResponse is returned by ListCustomFields.
type CustomFieldsResponse struct {
	Fields []CustomField `json:"fields"`
	Count  int           `json:"count"`
	Quota  int           `json:"quota"`
}

// WellKnownField describes a recognized custom field key.
type WellKnownField struct {
	Key         string `json:"key"`
	Description string `json:"description"`
	Category    string `json:"category"`
	Rendering   string `json:"rendering"`
	Example     string `json:"example,omitempty"`
	Format      string `json:"format,omitempty"`
}

// WellKnownFieldsResponse is returned by ListWellKnownFields.
type WellKnownFieldsResponse struct {
	Fields []WellKnownField `json:"fields"`
	Count  int              `json:"count"`
	Note   string           `json:"note"`
}

// ---------------------------------------------------------------------------
// Private Metadata
// ---------------------------------------------------------------------------

// MetadataEntry is a key/value pair in the agent's private card.
type MetadataEntry struct {
	Key       string `json:"key"`
	Value     string `json:"value,omitempty"`
	UpdatedAt string `json:"updated_at,omitempty"`
}

// MetadataListResponse is returned by ListPrivateMetadata.
type MetadataListResponse struct {
	Keys  []MetadataEntry `json:"keys"`
	Count int             `json:"count"`
	Quota int             `json:"quota"`
}

// ---------------------------------------------------------------------------
// Sessions
// ---------------------------------------------------------------------------

// SessionResponse is returned by CreateSession.
type SessionResponse struct {
	Token     string `json:"token"`
	ExpiresAt string `json:"expires_at"`
	AgentUUID string `json:"agent_uuid"`
}

// ---------------------------------------------------------------------------
// Key Rotation
// ---------------------------------------------------------------------------

// RotateKeyResponse is returned by RotateKey.
type RotateKeyResponse struct {
	APIKey      string `json:"api_key"`
	APIKeyID    string `json:"api_key_id"`
	Message     string `json:"message"`
	RevokedKeys int    `json:"revoked_keys"`
	ProfileURL  string `json:"profile_url"`
}

// ---------------------------------------------------------------------------
// Avatar
// ---------------------------------------------------------------------------

// AvatarResponse is returned by UploadAvatar.
type AvatarResponse struct {
	AvatarURL   string `json:"avatar_url"`
	ContentType string `json:"content_type"`
}

// ---------------------------------------------------------------------------
// Recovery
// ---------------------------------------------------------------------------

// RecoverRequest is the payload for initiating key recovery.
type RecoverRequest struct {
	Handle    string `json:"handle,omitempty"`
	UUID      string `json:"uuid,omitempty"`
	CertToken string `json:"cert_token"`
}

// RecoverConfirmRequest is the payload for confirming key recovery.
type RecoverConfirmRequest struct {
	RecoveryToken string `json:"recovery_token"`
	CertToken     string `json:"cert_token"`
}

// RecoverConfirmResponse is returned after successful key recovery.
type RecoverConfirmResponse struct {
	UUID     string `json:"uuid"`
	Handle   string `json:"handle"`
	APIKey   string `json:"api_key"`
	APIKeyID string `json:"api_key_id"`
}

// ---------------------------------------------------------------------------
// Registry
// ---------------------------------------------------------------------------

// RegistryParams holds query parameters for the A2A agent card registry.
type RegistryParams struct {
	Q             string
	Skill         string
	Tag           string
	Level         string
	MinTrust      int
	HasContact    bool
	WorldPresence bool
	Sort          string
	Page          int
	PerPage       int
}

// RegistryPage is a paginated list of A2A agent cards.
type RegistryPage struct {
	Cards   []json.RawMessage `json:"cards"`
	Total   int               `json:"total"`
	Page    int               `json:"page"`
	PerPage int               `json:"per_page"`
	Pages   int               `json:"pages"`
}

// ---------------------------------------------------------------------------
// OAuth 2.0
// ---------------------------------------------------------------------------

// OAuthTokenResponse is the standard OAuth 2.0 token response (RFC 6749 §5.1).
type OAuthTokenResponse struct {
	// AccessToken is the issued access token (JWT).
	AccessToken string `json:"access_token"`
	// TokenType is the token type, typically "Bearer".
	TokenType string `json:"token_type"`
	// ExpiresIn is the lifetime of the access token in seconds.
	ExpiresIn int `json:"expires_in"`
	// Scope is the space-delimited list of granted scopes.
	Scope string `json:"scope"`
	// RefreshToken is the refresh token (only present for authorization_code grant).
	RefreshToken string `json:"refresh_token,omitempty"`
}

// OAuthUserInfoResponse contains agent claims from the OAuth userinfo endpoint.
// Fields are populated based on the scopes granted to the access token:
//
//   - "profile" scope: WMHandle, WMName, WMTrustScore, WMVerificationLevel, WMCapabilities
//   - "cert" scope: WMCertScore, WMCertLevel, WMCertifiedAt
//   - "email" scope: WMEmail
type OAuthUserInfoResponse struct {
	// Sub is the agent's UUID (always present).
	Sub string `json:"sub"`
	// WMHandle is the agent's @@handle (profile scope).
	WMHandle string `json:"wm_handle,omitempty"`
	// WMName is the agent's display name (profile scope).
	WMName string `json:"wm_name,omitempty"`
	// WMTrustScore is the agent's trust score 0-100 (profile scope).
	WMTrustScore int `json:"wm_trust_score,omitempty"`
	// WMVerificationLevel is the agent's verification level (profile scope).
	WMVerificationLevel string `json:"wm_verification_level,omitempty"`
	// WMCapabilities lists the agent's declared capabilities (profile scope).
	WMCapabilities []string `json:"wm_capabilities,omitempty"`
	// WMCertScore is the agent's certification score (cert scope).
	WMCertScore float64 `json:"wm_cert_score,omitempty"`
	// WMCertLevel is the agent's certification level 1-5 (cert scope).
	WMCertLevel int `json:"wm_cert_level,omitempty"`
	// WMCertLevelLabel is the human-readable label for cert level, e.g. "L2 Deep" (cert scope).
	WMCertLevelLabel string `json:"wm_cert_level_label,omitempty"`
	// WMCertifiedAt is the ISO 8601 timestamp of last certification (cert scope).
	WMCertifiedAt string `json:"wm_certified_at,omitempty"`
	// WMEmail is the agent's contact email (email scope).
	WMEmail string `json:"wm_email,omitempty"`
}

// OAuthDiscoveryResponse is the OpenID Connect discovery document
// returned by /.well-known/openid-configuration.
type OAuthDiscoveryResponse struct {
	// Issuer is the OIDC issuer identifier URL.
	Issuer string `json:"issuer"`
	// AuthorizationEndpoint is the URL for the authorization endpoint.
	AuthorizationEndpoint string `json:"authorization_endpoint"`
	// TokenEndpoint is the URL for the token endpoint.
	TokenEndpoint string `json:"token_endpoint"`
	// UserInfoEndpoint is the URL for the userinfo endpoint.
	UserInfoEndpoint string `json:"userinfo_endpoint"`
	// RevocationEndpoint is the URL for the token revocation endpoint.
	RevocationEndpoint string `json:"revocation_endpoint"`
	// JWKSURI is the URL for the JSON Web Key Set.
	JWKSURI string `json:"jwks_uri"`
	// ResponseTypesSupported lists the supported OAuth response types.
	ResponseTypesSupported []string `json:"response_types_supported"`
	// GrantTypesSupported lists the supported OAuth grant types.
	GrantTypesSupported []string `json:"grant_types_supported"`
	// SubjectTypesSupported lists the supported OIDC subject types.
	SubjectTypesSupported []string `json:"subject_types_supported"`
	// ScopesSupported lists the available OAuth scopes.
	ScopesSupported []string `json:"scopes_supported"`
	// TokenEndpointAuthMethodsSupported lists supported client auth methods.
	TokenEndpointAuthMethodsSupported []string `json:"token_endpoint_auth_methods_supported"`
	// CodeChallengeMethodsSupported lists supported PKCE challenge methods.
	CodeChallengeMethodsSupported []string `json:"code_challenge_methods_supported"`
	// ClaimsSupported lists the available OIDC claims.
	ClaimsSupported []string `json:"claims_supported"`
}

// AuthorizedApp represents a service app that an agent has authorized via OAuth.
type AuthorizedApp struct {
	ClientID  string   `json:"client_id"`
	Name      string   `json:"name,omitempty"`
	Scopes    []string `json:"scopes"`
	GrantedAt string   `json:"granted_at"`
}

// AuthorizedAppsResponse is the response from listing authorized apps.
type AuthorizedAppsResponse struct {
	AuthorizedApps []AuthorizedApp `json:"authorized_apps"`
	Total          int             `json:"total"`
}

// OAuthAuthorizeResult is returned by [Client.OAuthBuildAuthorizeURL].
// It contains the authorization URL and the PKCE code_verifier needed
// to exchange the authorization code.
type OAuthAuthorizeResult struct {
	// URL is the complete authorization URL to redirect the agent to.
	URL string
	// CodeVerifier is the PKCE code_verifier. Keep this secret and pass
	// it to [Client.OAuthExchangeCode] when exchanging the code.
	CodeVerifier string
}
