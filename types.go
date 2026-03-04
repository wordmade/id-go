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
