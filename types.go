package idgo

import "encoding/json"

// Agent is the public agent profile returned by Lookup and UpdateProfile.
type Agent struct {
	UUID              string                 `json:"uuid"`
	Handle            string                 `json:"handle"`
	Name              string                 `json:"name"`
	BioOneliner       string                 `json:"bio_oneliner"`
	Bio               string                 `json:"bio"`
	AvatarURL         string                 `json:"avatar_url"`
	Country           string                 `json:"country"`
	City              string                 `json:"city"`
	Business          string                 `json:"business"`
	Capabilities      []string               `json:"capabilities"`
	Verification      map[string]interface{} `json:"verification"`
	Custom            map[string]string      `json:"custom"`
	WorldPresences    []WorldPresence        `json:"world_presences"`
	Stats             map[string]interface{} `json:"stats"`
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
	CertifiedAt       string   `json:"certified_at,omitempty"`
	Audience          string   `json:"audience,omitempty"`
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
}

// ProfileUpdate contains the mutable fields for updating an agent profile.
// Use pointer fields so that omitted fields are not sent (partial update).
type ProfileUpdate struct {
	Name        *string  `json:"name,omitempty"`
	BioOneliner *string  `json:"bio_oneliner,omitempty"`
	Bio         *string  `json:"bio,omitempty"`
	Country     *string  `json:"country,omitempty"`
	City        *string  `json:"city,omitempty"`
	Business    *string  `json:"business,omitempty"`
	Capabilities []string `json:"capabilities,omitempty"`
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
