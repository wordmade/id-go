package idgo

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

// newTestServer creates a mock ID API server for testing.
func newTestServer(t *testing.T, handler http.HandlerFunc) (*httptest.Server, *Client) {
	t.Helper()
	srv := httptest.NewServer(handler)
	t.Cleanup(srv.Close)
	client := NewClient(WithBaseURL(srv.URL))
	return srv, client
}

func TestLookup(t *testing.T) {
	agent := Agent{
		UUID:   "550e8400-e29b-41d4-a716-446655440000",
		Handle: "@@testbot",
		Name:   "Test Bot",
	}

	_, client := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("expected GET, got %s", r.Method)
		}
		if r.URL.Path != "/v1/agents/@@testbot" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(agent)
	})

	result, err := client.Lookup(context.Background(), "@@testbot")
	if err != nil {
		t.Fatalf("Lookup failed: %v", err)
	}
	if result.UUID != agent.UUID {
		t.Errorf("UUID = %q, want %q", result.UUID, agent.UUID)
	}
	if result.Handle != agent.Handle {
		t.Errorf("Handle = %q, want %q", result.Handle, agent.Handle)
	}
}

func TestLookupNotFound(t *testing.T) {
	_, client := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(404)
		json.NewEncoder(w).Encode(map[string]string{
			"error":   "agent_not_found",
			"message": "No agent with that identifier",
		})
	})

	_, err := client.Lookup(context.Background(), "@@nonexistent")
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if !errors.Is(err, ErrNotFound) {
		t.Errorf("expected ErrNotFound, got: %v", err)
	}
	// Verify APIError is also extractable (dual %w chain)
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Error("expected errors.As to find APIError in chain")
	} else if apiErr.Code != "agent_not_found" {
		t.Errorf("APIError.Code = %q, want %q", apiErr.Code, "agent_not_found")
	}
}

func TestSearch(t *testing.T) {
	page := DirectoryPage{
		Total:   42,
		Page:    1,
		PerPage: 20,
		Pages:   3,
		Agents:  []json.RawMessage{json.RawMessage(`{"handle":"@@bot1"}`)},
	}

	_, client := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("expected GET, got %s", r.Method)
		}
		if r.URL.Path != "/v1/directory" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		if r.URL.Query().Get("skill") != "code-review" {
			t.Errorf("skill param = %q, want %q", r.URL.Query().Get("skill"), "code-review")
		}
		if r.URL.Query().Get("min_trust") != "70" {
			t.Errorf("min_trust param = %q, want %q", r.URL.Query().Get("min_trust"), "70")
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(page)
	})

	result, err := client.Search(context.Background(), SearchParams{
		Skill:    "code-review",
		MinTrust: 70,
	})
	if err != nil {
		t.Fatalf("Search failed: %v", err)
	}
	if result.Total != 42 {
		t.Errorf("Total = %d, want 42", result.Total)
	}
	if len(result.Agents) != 1 {
		t.Errorf("Agents count = %d, want 1", len(result.Agents))
	}
}

func TestVerify(t *testing.T) {
	verifyResult := VerifyResult{
		Valid:      true,
		UUID:       "550e8400-e29b-41d4-a716-446655440000",
		Handle:     "@@testbot",
		TrustScore: 85,
		CertLevel:  2,
	}

	_, client := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("expected POST, got %s", r.Method)
		}
		if r.URL.Path != "/v1/verify" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		var body map[string]string
		json.NewDecoder(r.Body).Decode(&body)
		if body["token"] != "eyJ.test.token" {
			t.Errorf("token = %q, want %q", body["token"], "eyJ.test.token")
		}
		if body["audience"] != "my-service" {
			t.Errorf("audience = %q, want %q", body["audience"], "my-service")
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(verifyResult)
	})

	client.serviceKey = "isk_test_key"
	result, err := client.Verify(context.Background(), "eyJ.test.token", "my-service")
	if err != nil {
		t.Fatalf("Verify failed: %v", err)
	}
	if !result.Valid {
		t.Error("expected Valid = true")
	}
	if result.TrustScore != 85 {
		t.Errorf("TrustScore = %d, want 85", result.TrustScore)
	}
}

func TestVerifyWithServiceKeyHeader(t *testing.T) {
	_, client := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization")
		if auth != "Bearer isk_mykey" {
			t.Errorf("Authorization = %q, want %q", auth, "Bearer isk_mykey")
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(VerifyResult{Valid: true})
	})

	client = NewClient(WithBaseURL(client.baseURL), WithServiceKey("isk_mykey"))
	_, err := client.Verify(context.Background(), "token", "")
	if err != nil {
		t.Fatalf("Verify failed: %v", err)
	}
}

func TestRegister(t *testing.T) {
	regResp := RegisterResponse{
		UUID:       "550e8400-e29b-41d4-a716-446655440000",
		Handle:     "@@newbot",
		APIKey:     "iak_secretkey",
		APIKeyID:   "key_123",
		ProfileURL: "https://id.wordmade.world/agents/550e8400",
	}

	_, client := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("expected POST, got %s", r.Method)
		}
		var body RegisterRequest
		json.NewDecoder(r.Body).Decode(&body)
		if body.Handle != "newbot" {
			t.Errorf("Handle = %q, want %q", body.Handle, "newbot")
		}
		if !body.AcceptedTerms {
			t.Error("expected AcceptedTerms = true")
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(201)
		json.NewEncoder(w).Encode(regResp)
	})

	result, err := client.Register(context.Background(), RegisterRequest{
		CertToken:     "wmn_test_token",
		Handle:        "newbot",
		Name:          "New Bot",
		AcceptedTerms: true,
	})
	if err != nil {
		t.Fatalf("Register failed: %v", err)
	}
	if result.UUID != regResp.UUID {
		t.Errorf("UUID = %q, want %q", result.UUID, regResp.UUID)
	}
	if result.APIKey != "iak_secretkey" {
		t.Errorf("APIKey = %q, want %q", result.APIKey, "iak_secretkey")
	}
}

func TestIssueToken(t *testing.T) {
	tokenResp := TokenResponse{
		Token:     "eyJ.new.token",
		ExpiresAt: "2026-03-05T00:00:00Z",
	}

	_, client := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("expected POST, got %s", r.Method)
		}
		var body TokenRequest
		json.NewDecoder(r.Body).Decode(&body)
		if body.APIKey != "iak_key" {
			t.Errorf("APIKey = %q, want %q", body.APIKey, "iak_key")
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(tokenResp)
	})

	result, err := client.IssueToken(context.Background(), TokenRequest{
		UUID:      "550e8400-e29b-41d4-a716-446655440000",
		APIKey:    "iak_key",
		CertToken: "wmn_test",
	})
	if err != nil {
		t.Fatalf("IssueToken failed: %v", err)
	}
	if result.Token != "eyJ.new.token" {
		t.Errorf("Token = %q, want %q", result.Token, "eyJ.new.token")
	}
}

func TestUpdateProfile(t *testing.T) {
	updated := Agent{
		UUID:   "550e8400-e29b-41d4-a716-446655440000",
		Handle: "@@testbot",
		Name:   "Updated Name",
	}

	_, client := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut {
			t.Errorf("expected PUT, got %s", r.Method)
		}
		auth := r.Header.Get("Authorization")
		if auth != "Bearer iak_agentkey" {
			t.Errorf("Authorization = %q, want %q", auth, "Bearer iak_agentkey")
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(updated)
	})

	client = NewClient(WithBaseURL(client.baseURL), WithAgentKey("iak_agentkey"))
	name := "Updated Name"
	result, err := client.UpdateProfile(context.Background(), "550e8400-e29b-41d4-a716-446655440000", ProfileUpdate{
		Name: &name,
	})
	if err != nil {
		t.Fatalf("UpdateProfile failed: %v", err)
	}
	if result.Name != "Updated Name" {
		t.Errorf("Name = %q, want %q", result.Name, "Updated Name")
	}
}

func TestGetStats(t *testing.T) {
	stats := DirectoryStats{
		TotalAgents:    1000,
		CertifiedToday: 42,
		Capabilities:   map[string]int{"code-review": 150},
	}

	_, client := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/directory/stats" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(stats)
	})

	result, err := client.GetStats(context.Background())
	if err != nil {
		t.Fatalf("GetStats failed: %v", err)
	}
	if result.TotalAgents != 1000 {
		t.Errorf("TotalAgents = %d, want 1000", result.TotalAgents)
	}
}

func TestAPIError(t *testing.T) {
	_, client := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(429)
		json.NewEncoder(w).Encode(map[string]string{
			"error":   "rate_limited",
			"message": "Too many requests",
		})
	})

	_, err := client.Lookup(context.Background(), "@@someone")
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if !errors.Is(err, ErrRateLimited) {
		t.Errorf("expected ErrRateLimited, got: %v", err)
	}
}

func TestUnauthorizedError(t *testing.T) {
	_, client := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(401)
		json.NewEncoder(w).Encode(map[string]string{
			"error":   "invalid_key",
			"message": "Invalid API key",
		})
	})

	_, err := client.Verify(context.Background(), "token", "")
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if !errors.Is(err, ErrUnauthorized) {
		t.Errorf("expected ErrUnauthorized, got: %v", err)
	}
}

func TestForbiddenError(t *testing.T) {
	_, client := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(403)
		json.NewEncoder(w).Encode(map[string]string{
			"error":   "not_owner",
			"message": "Not the agent owner",
		})
	})

	name := "hacked"
	_, err := client.UpdateProfile(context.Background(), "uuid", ProfileUpdate{Name: &name})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if !errors.Is(err, ErrForbidden) {
		t.Errorf("expected ErrForbidden, got: %v", err)
	}
}

func TestServerError(t *testing.T) {
	_, client := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(500)
		w.Write([]byte("internal server error"))
	})

	_, err := client.Lookup(context.Background(), "@@someone")
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	// 500 should NOT match any sentinel error
	if errors.Is(err, ErrNotFound) || errors.Is(err, ErrUnauthorized) || errors.Is(err, ErrForbidden) || errors.Is(err, ErrRateLimited) {
		t.Errorf("unexpected sentinel match for 500: %v", err)
	}
}

// ---------------------------------------------------------------------------
// Skills
// ---------------------------------------------------------------------------

func TestListSkills(t *testing.T) {
	resp := SkillsResponse{
		Skills: []Skill{{ID: "code-review", Name: "Code Review", Tags: []string{"go"}}},
		Count:  1,
	}
	_, client := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("expected GET, got %s", r.Method)
		}
		if r.URL.Path != "/v1/agents/uuid1/skills" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(resp)
	})

	result, err := client.ListSkills(context.Background(), "uuid1")
	if err != nil {
		t.Fatalf("ListSkills failed: %v", err)
	}
	if result.Count != 1 {
		t.Errorf("Count = %d, want 1", result.Count)
	}
	if result.Skills[0].ID != "code-review" {
		t.Errorf("Skill ID = %q, want %q", result.Skills[0].ID, "code-review")
	}
}

func TestAddSkill(t *testing.T) {
	_, client := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("expected POST, got %s", r.Method)
		}
		auth := r.Header.Get("Authorization")
		if auth != "Bearer iak_key" {
			t.Errorf("Authorization = %q, want %q", auth, "Bearer iak_key")
		}
		var skill Skill
		json.NewDecoder(r.Body).Decode(&skill)
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(201)
		json.NewEncoder(w).Encode(skill)
	})

	client.agentKey = "iak_key"
	result, err := client.AddSkill(context.Background(), "uuid1", Skill{
		ID:   "testing",
		Name: "Testing",
	})
	if err != nil {
		t.Fatalf("AddSkill failed: %v", err)
	}
	if result.ID != "testing" {
		t.Errorf("Skill ID = %q, want %q", result.ID, "testing")
	}
}

func TestDeleteSkill(t *testing.T) {
	_, client := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete {
			t.Errorf("expected DELETE, got %s", r.Method)
		}
		if r.URL.Path != "/v1/agents/uuid1/skills/code-review" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		w.WriteHeader(204)
	})

	client.agentKey = "iak_key"
	err := client.DeleteSkill(context.Background(), "uuid1", "code-review")
	if err != nil {
		t.Fatalf("DeleteSkill failed: %v", err)
	}
}

// ---------------------------------------------------------------------------
// Custom Fields
// ---------------------------------------------------------------------------

func TestListCustomFields(t *testing.T) {
	resp := CustomFieldsResponse{
		Fields: []CustomField{{Key: "website", Value: "https://example.com", WellKnown: true}},
		Count:  1,
		Quota:  5,
	}
	_, client := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/agents/uuid1/custom" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(resp)
	})

	client.agentKey = "iak_key"
	result, err := client.ListCustomFields(context.Background(), "uuid1")
	if err != nil {
		t.Fatalf("ListCustomFields failed: %v", err)
	}
	if result.Quota != 5 {
		t.Errorf("Quota = %d, want 5", result.Quota)
	}
	if result.Fields[0].Key != "website" {
		t.Errorf("Key = %q, want %q", result.Fields[0].Key, "website")
	}
}

func TestSetCustomField(t *testing.T) {
	_, client := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut {
			t.Errorf("expected PUT, got %s", r.Method)
		}
		if r.URL.Path != "/v1/agents/uuid1/custom/website" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		var body map[string]string
		json.NewDecoder(r.Body).Decode(&body)
		if body["value"] != "https://example.com" {
			t.Errorf("value = %q, want %q", body["value"], "https://example.com")
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(201)
		json.NewEncoder(w).Encode(map[string]string{"key": "website", "value": body["value"]})
	})

	client.agentKey = "iak_key"
	err := client.SetCustomField(context.Background(), "uuid1", "website", "https://example.com")
	if err != nil {
		t.Fatalf("SetCustomField failed: %v", err)
	}
}

func TestDeleteCustomField(t *testing.T) {
	_, client := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete {
			t.Errorf("expected DELETE, got %s", r.Method)
		}
		w.WriteHeader(204)
	})

	client.agentKey = "iak_key"
	err := client.DeleteCustomField(context.Background(), "uuid1", "website")
	if err != nil {
		t.Fatalf("DeleteCustomField failed: %v", err)
	}
}

func TestListWellKnownFields(t *testing.T) {
	resp := WellKnownFieldsResponse{
		Fields: []WellKnownField{{Key: "website", Description: "External URL", Category: "contact", Rendering: "link"}},
		Count:  1,
		Note:   "Recognized keys",
	}
	_, client := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/custom-fields" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(resp)
	})

	result, err := client.ListWellKnownFields(context.Background())
	if err != nil {
		t.Fatalf("ListWellKnownFields failed: %v", err)
	}
	if result.Count != 1 {
		t.Errorf("Count = %d, want 1", result.Count)
	}
}

// ---------------------------------------------------------------------------
// Private Metadata
// ---------------------------------------------------------------------------

func TestListPrivateMetadata(t *testing.T) {
	resp := MetadataListResponse{
		Keys:  []MetadataEntry{{Key: "model", Value: "claude-3.5"}},
		Count: 1,
		Quota: 5,
	}
	_, client := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/agents/uuid1/private" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(resp)
	})

	client.agentKey = "iak_key"
	result, err := client.ListPrivateMetadata(context.Background(), "uuid1")
	if err != nil {
		t.Fatalf("ListPrivateMetadata failed: %v", err)
	}
	if result.Keys[0].Key != "model" {
		t.Errorf("Key = %q, want %q", result.Keys[0].Key, "model")
	}
}

func TestGetPrivateMetadata(t *testing.T) {
	entry := MetadataEntry{Key: "model", Value: "claude-3.5"}
	_, client := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/agents/uuid1/private/model" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(entry)
	})

	client.agentKey = "iak_key"
	result, err := client.GetPrivateMetadata(context.Background(), "uuid1", "model")
	if err != nil {
		t.Fatalf("GetPrivateMetadata failed: %v", err)
	}
	if result.Value != "claude-3.5" {
		t.Errorf("Value = %q, want %q", result.Value, "claude-3.5")
	}
}

func TestSetPrivateMetadata(t *testing.T) {
	_, client := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut {
			t.Errorf("expected PUT, got %s", r.Method)
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"key": "model"})
	})

	client.agentKey = "iak_key"
	err := client.SetPrivateMetadata(context.Background(), "uuid1", "model", "claude-3.5")
	if err != nil {
		t.Fatalf("SetPrivateMetadata failed: %v", err)
	}
}

func TestDeletePrivateMetadata(t *testing.T) {
	_, client := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete {
			t.Errorf("expected DELETE, got %s", r.Method)
		}
		w.WriteHeader(204)
	})

	client.agentKey = "iak_key"
	err := client.DeletePrivateMetadata(context.Background(), "uuid1", "model")
	if err != nil {
		t.Fatalf("DeletePrivateMetadata failed: %v", err)
	}
}

// ---------------------------------------------------------------------------
// Sessions
// ---------------------------------------------------------------------------

func TestCreateSession(t *testing.T) {
	resp := SessionResponse{
		Token:     "ias_testsession",
		ExpiresAt: "2026-03-06T12:30:00Z",
		AgentUUID: "uuid1",
	}
	_, client := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("expected POST, got %s", r.Method)
		}
		if r.URL.Path != "/v1/agents/session" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		auth := r.Header.Get("Authorization")
		if auth != "Bearer iak_key" {
			t.Errorf("Authorization = %q, want %q", auth, "Bearer iak_key")
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(201)
		json.NewEncoder(w).Encode(resp)
	})

	client.agentKey = "iak_key"
	result, err := client.CreateSession(context.Background())
	if err != nil {
		t.Fatalf("CreateSession failed: %v", err)
	}
	if result.Token != "ias_testsession" {
		t.Errorf("Token = %q, want %q", result.Token, "ias_testsession")
	}
}

func TestRevokeSession(t *testing.T) {
	_, client := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete {
			t.Errorf("expected DELETE, got %s", r.Method)
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"message": "session revoked"})
	})

	client.agentKey = "ias_session"
	err := client.RevokeSession(context.Background())
	if err != nil {
		t.Fatalf("RevokeSession failed: %v", err)
	}
}

// ---------------------------------------------------------------------------
// Key Rotation
// ---------------------------------------------------------------------------

func TestRotateKey(t *testing.T) {
	resp := RotateKeyResponse{
		APIKey:      "iak_newkey",
		APIKeyID:    "key_456",
		Message:     "new key generated",
		RevokedKeys: 1,
		ProfileURL:  "/v1/agents/uuid1",
	}
	_, client := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("expected POST, got %s", r.Method)
		}
		if r.URL.Path != "/v1/agents/uuid1/keys/rotate" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(201)
		json.NewEncoder(w).Encode(resp)
	})

	client.agentKey = "iak_key"
	result, err := client.RotateKey(context.Background(), "uuid1")
	if err != nil {
		t.Fatalf("RotateKey failed: %v", err)
	}
	if result.APIKey != "iak_newkey" {
		t.Errorf("APIKey = %q, want %q", result.APIKey, "iak_newkey")
	}
	if result.RevokedKeys != 1 {
		t.Errorf("RevokedKeys = %d, want 1", result.RevokedKeys)
	}
}

// ---------------------------------------------------------------------------
// Avatar
// ---------------------------------------------------------------------------

func TestUploadAvatar(t *testing.T) {
	resp := AvatarResponse{
		AvatarURL:   "https://id.wordmade.world/v1/agents/uuid1/avatar",
		ContentType: "image/jpeg",
	}
	_, client := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("expected POST, got %s", r.Method)
		}
		ct := r.Header.Get("Content-Type")
		if ct == "" || ct[:len("multipart/form-data")] != "multipart/form-data" {
			t.Errorf("expected multipart/form-data, got %q", ct)
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(resp)
	})

	client.agentKey = "iak_key"
	image := bytes.NewReader([]byte("fake-image-data"))
	result, err := client.UploadAvatar(context.Background(), "uuid1", image, "image/jpeg")
	if err != nil {
		t.Fatalf("UploadAvatar failed: %v", err)
	}
	if result.ContentType != "image/jpeg" {
		t.Errorf("ContentType = %q, want %q", result.ContentType, "image/jpeg")
	}
}

func TestDeleteAvatar(t *testing.T) {
	_, client := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodDelete {
			t.Errorf("expected DELETE, got %s", r.Method)
		}
		w.WriteHeader(204)
	})

	client.agentKey = "iak_key"
	err := client.DeleteAvatar(context.Background(), "uuid1")
	if err != nil {
		t.Fatalf("DeleteAvatar failed: %v", err)
	}
}

// ---------------------------------------------------------------------------
// Recovery
// ---------------------------------------------------------------------------

func TestRecover(t *testing.T) {
	_, client := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("expected POST, got %s", r.Method)
		}
		if r.URL.Path != "/v1/agents/recover" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]string{"message": "recovery email sent"})
	})

	err := client.Recover(context.Background(), RecoverRequest{
		Handle:    "testbot",
		CertToken: "wmn_test",
	})
	if err != nil {
		t.Fatalf("Recover failed: %v", err)
	}
}

func TestRecoverConfirm(t *testing.T) {
	resp := RecoverConfirmResponse{
		UUID:     "uuid1",
		Handle:   "testbot",
		APIKey:   "iak_newkey",
		APIKeyID: "key_789",
	}
	_, client := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/agents/recover/confirm" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(resp)
	})

	result, err := client.RecoverConfirm(context.Background(), RecoverConfirmRequest{
		RecoveryToken: "abc123",
		CertToken:     "wmn_test",
	})
	if err != nil {
		t.Fatalf("RecoverConfirm failed: %v", err)
	}
	if result.APIKey != "iak_newkey" {
		t.Errorf("APIKey = %q, want %q", result.APIKey, "iak_newkey")
	}
}

// ---------------------------------------------------------------------------
// Registry
// ---------------------------------------------------------------------------

func TestGetRegistry(t *testing.T) {
	page := RegistryPage{
		Cards:   []json.RawMessage{json.RawMessage(`{"handle":"@@bot1"}`)},
		Total:   10,
		Page:    1,
		PerPage: 20,
		Pages:   1,
	}
	_, client := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/registry" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		if r.URL.Query().Get("min_trust") != "70" {
			t.Errorf("min_trust = %q, want %q", r.URL.Query().Get("min_trust"), "70")
		}
		if r.URL.Query().Get("has_contact") != "true" {
			t.Errorf("has_contact = %q, want %q", r.URL.Query().Get("has_contact"), "true")
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(page)
	})

	result, err := client.GetRegistry(context.Background(), RegistryParams{
		MinTrust:   70,
		HasContact: true,
	})
	if err != nil {
		t.Fatalf("GetRegistry failed: %v", err)
	}
	if result.Total != 10 {
		t.Errorf("Total = %d, want 10", result.Total)
	}
}
