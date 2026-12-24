package idgo

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
	"unicode/utf8"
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
		if auth := r.Header.Get("Authorization"); auth != "" {
			t.Errorf("Authorization = %q, want none", auth)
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

func TestReplaceSkills(t *testing.T) {
	resp := SkillsResponse{
		Skills: []Skill{
			{ID: "code-review", Name: "Code Review"},
			{ID: "testing", Name: "Testing"},
		},
		Count: 2,
	}
	_, client := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut {
			t.Errorf("expected PUT, got %s", r.Method)
		}
		if r.URL.Path != "/v1/agents/uuid1/skills" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		auth := r.Header.Get("Authorization")
		if auth != "Bearer iak_key" {
			t.Errorf("Authorization = %q, want %q", auth, "Bearer iak_key")
		}
		var body map[string][]Skill
		json.NewDecoder(r.Body).Decode(&body)
		if len(body["skills"]) != 2 {
			t.Errorf("skills count = %d, want 2", len(body["skills"]))
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(resp)
	})

	client.agentKey = "iak_key"
	result, err := client.ReplaceSkills(context.Background(), "uuid1", []Skill{
		{ID: "code-review", Name: "Code Review"},
		{ID: "testing", Name: "Testing"},
	})
	if err != nil {
		t.Fatalf("ReplaceSkills failed: %v", err)
	}
	if result.Count != 2 {
		t.Errorf("Count = %d, want 2", result.Count)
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
		if !strings.HasPrefix(ct, "multipart/form-data") {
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

func TestUploadAvatarContentType(t *testing.T) {
	for _, tt := range []struct{ given, want string }{
		{"image/png", "image/png"},
		{"", "application/octet-stream"},
	} {
		var got, body string
		_, client := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
			file, header, err := r.FormFile("avatar")
			if err != nil {
				t.Errorf("FormFile: %v", err)
				return
			}
			defer file.Close()
			data, _ := io.ReadAll(file)
			got, body = header.Header.Get("Content-Type"), string(data)
			w.Write([]byte("{}"))
		})
		if _, err := client.UploadAvatar(context.Background(), "uuid1", strings.NewReader("image"), tt.given); err != nil {
			t.Fatalf("UploadAvatar(%q) failed: %v", tt.given, err)
		}
		if got != tt.want || body != "image" {
			t.Errorf("content type %q sent as %q with body %q, want %q", tt.given, got, body, tt.want)
		}
	}
}

func TestUploadAvatarBadContentType(t *testing.T) {
	_, client := newTestServer(t, func(http.ResponseWriter, *http.Request) {
		t.Error("the request was sent")
	})
	for _, contentType := range []string{
		"image/png\r\nX-Other: 1",
		"image/png\r\n",
		"image/png;\r\n\r\nx=1",
	} {
		if _, err := client.UploadAvatar(context.Background(), "uuid1", strings.NewReader("image"), contentType); err == nil {
			t.Errorf("content type %q: expected an error", contentType)
		}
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

// ---------------------------------------------------------------------------
// OAuth 2.0
// ---------------------------------------------------------------------------

func TestOAuthClientCredentials(t *testing.T) {
	tokenResp := OAuthTokenResponse{
		AccessToken: "eyJ.oauth.token",
		TokenType:   "Bearer",
		ExpiresIn:   3600,
		Scope:       "profile cert",
	}

	_, client := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("expected POST, got %s", r.Method)
		}
		if r.URL.Path != "/v1/oauth/token" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		ct := r.Header.Get("Content-Type")
		if !strings.HasPrefix(ct, "application/x-www-form-urlencoded") {
			t.Errorf("Content-Type = %q, want application/x-www-form-urlencoded", ct)
		}
		if err := r.ParseForm(); err != nil {
			t.Fatalf("ParseForm: %v", err)
		}
		if r.PostForm.Get("grant_type") != "client_credentials" {
			t.Errorf("grant_type = %q, want client_credentials", r.PostForm.Get("grant_type"))
		}
		if r.PostForm.Get("client_id") != "wid_testclient" {
			t.Errorf("client_id = %q, want wid_testclient", r.PostForm.Get("client_id"))
		}
		if r.PostForm.Get("client_secret") != "secret123" {
			t.Errorf("client_secret = %q, want secret123", r.PostForm.Get("client_secret"))
		}
		if r.PostForm.Get("scope") != "profile cert" {
			t.Errorf("scope = %q, want %q", r.PostForm.Get("scope"), "profile cert")
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(tokenResp)
	})

	result, err := client.OAuthClientCredentials(context.Background(), "wid_testclient", "secret123", "profile cert")
	if err != nil {
		t.Fatalf("OAuthClientCredentials failed: %v", err)
	}
	if result.AccessToken != "eyJ.oauth.token" {
		t.Errorf("AccessToken = %q, want %q", result.AccessToken, "eyJ.oauth.token")
	}
	if result.TokenType != "Bearer" {
		t.Errorf("TokenType = %q, want Bearer", result.TokenType)
	}
	if result.ExpiresIn != 3600 {
		t.Errorf("ExpiresIn = %d, want 3600", result.ExpiresIn)
	}
}

func TestOAuthClientCredentialsError(t *testing.T) {
	_, client := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(401)
		json.NewEncoder(w).Encode(map[string]string{
			"error":   "invalid_client",
			"message": "Invalid client credentials",
		})
	})

	_, err := client.OAuthClientCredentials(context.Background(), "bad_id", "bad_secret", "")
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if !errors.Is(err, ErrUnauthorized) {
		t.Errorf("expected ErrUnauthorized, got: %v", err)
	}
}

func TestOAuthErrorDescription(t *testing.T) {
	// OAuth endpoints return error_description instead of message (RFC 6749 §5.2).
	// Verify that parseAPIError extracts it correctly.
	_, client := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(401)
		json.NewEncoder(w).Encode(map[string]string{
			"error":             "invalid_client",
			"error_description": "The client credentials are invalid",
		})
	})

	_, err := client.OAuthClientCredentials(context.Background(), "bad", "bad", "")
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	if !errors.Is(err, ErrUnauthorized) {
		t.Errorf("expected ErrUnauthorized, got: %v", err)
	}
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		t.Fatal("expected errors.As to find APIError")
	}
	if apiErr.Message != "The client credentials are invalid" {
		t.Errorf("Message = %q, want %q", apiErr.Message, "The client credentials are invalid")
	}
	if apiErr.Code != "invalid_client" {
		t.Errorf("Code = %q, want %q", apiErr.Code, "invalid_client")
	}
}

func TestOAuthBuildAuthorizeURL(t *testing.T) {
	client := NewClient(WithBaseURL("https://id.example.com"))
	result, err := client.OAuthBuildAuthorizeURL("wid_abc", "https://app.example.com/callback", "profile", "xyzstate")
	if err != nil {
		t.Fatalf("OAuthBuildAuthorizeURL failed: %v", err)
	}

	parsed, err := url.Parse(result.URL)
	if err != nil {
		t.Fatalf("parse URL: %v", err)
	}
	if parsed.Host != "id.example.com" {
		t.Errorf("host = %q, want id.example.com", parsed.Host)
	}
	if parsed.Path != "/v1/oauth/authorize" {
		t.Errorf("path = %q, want /v1/oauth/authorize", parsed.Path)
	}
	q := parsed.Query()
	if q.Get("response_type") != "code" {
		t.Errorf("response_type = %q, want code", q.Get("response_type"))
	}
	if q.Get("client_id") != "wid_abc" {
		t.Errorf("client_id = %q, want wid_abc", q.Get("client_id"))
	}
	if q.Get("state") != "xyzstate" {
		t.Errorf("state = %q, want xyzstate", q.Get("state"))
	}
	if q.Get("code_challenge_method") != "S256" {
		t.Errorf("code_challenge_method = %q, want S256", q.Get("code_challenge_method"))
	}

	// Verify PKCE: sha256(verifier) should equal the code_challenge
	if result.CodeVerifier == "" {
		t.Fatal("CodeVerifier is empty")
	}
	h := sha256.Sum256([]byte(result.CodeVerifier))
	expectedChallenge := base64.RawURLEncoding.EncodeToString(h[:])
	if q.Get("code_challenge") != expectedChallenge {
		t.Errorf("code_challenge mismatch: got %q, want %q", q.Get("code_challenge"), expectedChallenge)
	}
}

func TestOAuthBuildAuthorizeURLEmptyState(t *testing.T) {
	client := NewClient(WithBaseURL("https://id.example.com"))
	_, err := client.OAuthBuildAuthorizeURL("wid_abc", "https://app.example.com/callback", "", "")
	if err == nil {
		t.Fatal("expected error for empty state, got nil")
	}
	if !strings.Contains(err.Error(), "state") {
		t.Errorf("error should mention state, got: %v", err)
	}
}

func TestOAuthExchangeCode(t *testing.T) {
	tokenResp := OAuthTokenResponse{
		AccessToken:  "eyJ.access",
		TokenType:    "Bearer",
		ExpiresIn:    3600,
		Scope:        "profile",
		RefreshToken: "rt_abc123",
	}

	_, client := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("expected POST, got %s", r.Method)
		}
		if err := r.ParseForm(); err != nil {
			t.Fatalf("ParseForm: %v", err)
		}
		if r.PostForm.Get("grant_type") != "authorization_code" {
			t.Errorf("grant_type = %q, want authorization_code", r.PostForm.Get("grant_type"))
		}
		if r.PostForm.Get("code") != "authcode123" {
			t.Errorf("code = %q, want authcode123", r.PostForm.Get("code"))
		}
		if r.PostForm.Get("code_verifier") != "myverifier" {
			t.Errorf("code_verifier = %q, want myverifier", r.PostForm.Get("code_verifier"))
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(tokenResp)
	})

	result, err := client.OAuthExchangeCode(context.Background(), "wid_abc", "secret", "authcode123", "https://app.example.com/callback", "myverifier")
	if err != nil {
		t.Fatalf("OAuthExchangeCode failed: %v", err)
	}
	if result.RefreshToken != "rt_abc123" {
		t.Errorf("RefreshToken = %q, want rt_abc123", result.RefreshToken)
	}
}

func TestOAuthRefreshToken(t *testing.T) {
	tokenResp := OAuthTokenResponse{
		AccessToken:  "eyJ.new.access",
		TokenType:    "Bearer",
		ExpiresIn:    3600,
		Scope:        "profile",
		RefreshToken: "rt_new456",
	}

	_, client := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil {
			t.Fatalf("ParseForm: %v", err)
		}
		if r.PostForm.Get("grant_type") != "refresh_token" {
			t.Errorf("grant_type = %q, want refresh_token", r.PostForm.Get("grant_type"))
		}
		if r.PostForm.Get("refresh_token") != "rt_old123" {
			t.Errorf("refresh_token = %q, want rt_old123", r.PostForm.Get("refresh_token"))
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(tokenResp)
	})

	result, err := client.OAuthRefreshToken(context.Background(), "wid_abc", "secret", "rt_old123", "")
	if err != nil {
		t.Fatalf("OAuthRefreshToken failed: %v", err)
	}
	if result.AccessToken != "eyJ.new.access" {
		t.Errorf("AccessToken = %q, want eyJ.new.access", result.AccessToken)
	}
	if result.RefreshToken != "rt_new456" {
		t.Errorf("RefreshToken = %q, want rt_new456", result.RefreshToken)
	}
}

func TestOAuthUserInfo(t *testing.T) {
	info := OAuthUserInfoResponse{
		Sub:         "550e8400-e29b-41d4-a716-446655440000",
		WMHandle:    "@@testbot",
		WMName:      "Test Bot",
		WMCertLevel: 2,
	}

	_, client := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("expected GET, got %s", r.Method)
		}
		if r.URL.Path != "/v1/oauth/userinfo" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		auth := r.Header.Get("Authorization")
		if auth != "Bearer eyJ.access.token" {
			t.Errorf("Authorization = %q, want %q", auth, "Bearer eyJ.access.token")
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(info)
	})

	result, err := client.OAuthUserInfo(context.Background(), "eyJ.access.token")
	if err != nil {
		t.Fatalf("OAuthUserInfo failed: %v", err)
	}
	if result.Sub != "550e8400-e29b-41d4-a716-446655440000" {
		t.Errorf("Sub = %q, want UUID", result.Sub)
	}
	if result.WMHandle != "@@testbot" {
		t.Errorf("WMHandle = %q, want @@testbot", result.WMHandle)
	}
	if result.WMCertLevel != 2 {
		t.Errorf("WMCertLevel = %d, want 2", result.WMCertLevel)
	}
}

func TestOAuthUserInfoEmptyToken(t *testing.T) {
	client := NewClient(WithBaseURL("https://id.example.com"))
	_, err := client.OAuthUserInfo(context.Background(), "")
	if err == nil {
		t.Fatal("expected error for empty access token, got nil")
	}
	if !strings.Contains(err.Error(), "access token") {
		t.Errorf("error should mention access token, got: %v", err)
	}
}

func TestOAuthRevoke(t *testing.T) {
	_, client := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("expected POST, got %s", r.Method)
		}
		if r.URL.Path != "/v1/oauth/revoke" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		if err := r.ParseForm(); err != nil {
			t.Fatalf("ParseForm: %v", err)
		}
		if r.PostForm.Get("token") != "rt_revokeme" {
			t.Errorf("token = %q, want rt_revokeme", r.PostForm.Get("token"))
		}
		if r.PostForm.Get("token_type_hint") != "refresh_token" {
			t.Errorf("token_type_hint = %q, want refresh_token", r.PostForm.Get("token_type_hint"))
		}
		w.WriteHeader(http.StatusOK)
	})

	err := client.OAuthRevoke(context.Background(), "wid_abc", "secret", "rt_revokeme", "refresh_token")
	if err != nil {
		t.Fatalf("OAuthRevoke failed: %v", err)
	}
}

func TestOAuthDiscovery(t *testing.T) {
	discovery := OAuthDiscoveryResponse{
		Issuer:                "https://id.wordmade.world",
		TokenEndpoint:         "https://id.wordmade.world/v1/oauth/token",
		AuthorizationEndpoint: "https://id.wordmade.world/v1/oauth/authorize",
		UserInfoEndpoint:      "https://id.wordmade.world/v1/oauth/userinfo",
		ScopesSupported:       []string{"profile", "cert", "email"},
	}

	_, client := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("expected GET, got %s", r.Method)
		}
		if r.URL.Path != "/.well-known/openid-configuration" {
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(discovery)
	})

	result, err := client.OAuthDiscovery(context.Background())
	if err != nil {
		t.Fatalf("OAuthDiscovery failed: %v", err)
	}
	if result.Issuer != "https://id.wordmade.world" {
		t.Errorf("Issuer = %q, want https://id.wordmade.world", result.Issuer)
	}
	if len(result.ScopesSupported) != 3 {
		t.Errorf("ScopesSupported count = %d, want 3", len(result.ScopesSupported))
	}
}

func TestGeneratePKCE(t *testing.T) {
	verifier, challenge, err := generatePKCE()
	if err != nil {
		t.Fatalf("generatePKCE failed: %v", err)
	}
	// 32 bytes → 43 chars in base64url (no padding)
	if len(verifier) != 43 {
		t.Errorf("verifier length = %d, want 43", len(verifier))
	}
	if len(challenge) != 43 {
		t.Errorf("challenge length = %d, want 43", len(challenge))
	}
	// Verify S256 relationship
	h := sha256.Sum256([]byte(verifier))
	expected := base64.RawURLEncoding.EncodeToString(h[:])
	if challenge != expected {
		t.Errorf("challenge = %q, want sha256(verifier) = %q", challenge, expected)
	}
	// Verify uniqueness (two calls should produce different values)
	v2, _, err := generatePKCE()
	if err != nil {
		t.Fatalf("second generatePKCE failed: %v", err)
	}
	if verifier == v2 {
		t.Error("two generatePKCE calls returned identical verifiers")
	}
}

// ---------------------------------------------------------------------------
// Options, partial updates and error text
// ---------------------------------------------------------------------------

func TestWithTimeoutLeavesCallersClientAlone(t *testing.T) {
	for _, timeoutFirst := range []bool{false, true} {
		own := &http.Client{Timeout: time.Minute}
		opts := []Option{WithHTTPClient(own), WithTimeout(time.Second)}
		if timeoutFirst {
			opts[0], opts[1] = opts[1], opts[0]
		}
		c := NewClient(opts...)
		if own.Timeout != time.Minute {
			t.Errorf("timeout first %v: the caller's client was changed to %v", timeoutFirst, own.Timeout)
		}
		if c.httpClient.Timeout != time.Second {
			t.Errorf("timeout first %v: Timeout = %v, want 1s", timeoutFirst, c.httpClient.Timeout)
		}
	}
	own := &http.Client{}
	if c := NewClient(WithHTTPClient(own)); c.httpClient != own {
		t.Error("without WithTimeout the caller's client must be used as it is")
	}
}

func TestProfileUpdateCapabilities(t *testing.T) {
	name := "A"
	for _, tt := range []struct {
		update ProfileUpdate
		want   string
	}{
		{ProfileUpdate{Name: &name}, `{"name":"A"}`},
		{ProfileUpdate{Name: &name, Capabilities: []string{}}, `{"name":"A","capabilities":[]}`},
		{ProfileUpdate{Capabilities: []string{"x"}}, `{"capabilities":["x"]}`},
	} {
		var got string
		_, client := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
			data, _ := io.ReadAll(r.Body)
			got = string(data)
			w.Write([]byte("{}"))
		})
		if _, err := client.UpdateProfile(context.Background(), "uuid1", tt.update); err != nil {
			t.Fatalf("UpdateProfile failed: %v", err)
		}
		if got != tt.want {
			t.Errorf("sent %s, want %s", got, tt.want)
		}
	}
}

func TestErrorTextIsShortAndHasNoKeys(t *testing.T) {
	const secret = "0123456789abcdef0123" // gitleaks:allow (made up)
	filler := strings.Repeat("é ", 300)
	for name, body := range map[string]string{
		"page":            "<html>\n" + filler + "</html>",
		"agent key":       "echo iak_" + secret + " end",
		"bearer":          "echo Authorization: Bearer " + secret + " end",
		"token":           "echo eyJhbGciOi." + secret + ".sig end",
		"unknown kind":    `{"client_secret":"` + secret + `"}`,
		"key at the cut":  strings.Repeat("a ", 95) + "iak_" + secret,
		"in the message":  `{"error":"bad","message":"key iak_` + secret + ` is wrong"}`,
		"refresh token":   `{"error":"bad","message":"token rt_` + secret + ` is used"}`,
		"in the code":     `{"error":"iak_` + secret + `","message":"m"}`,
		"long message":    `{"error":"bad","message":"` + filler + `"}`,
		"in OAuth's text": `{"error":"bad","error_description":"pass wmn_` + secret + `"}`,
	} {
		t.Run(name, func(t *testing.T) {
			apiErr := parseAPIError([]byte(body), 502)
			text := apiErr.Error()
			if strings.Contains(text, secret[:6]) {
				t.Errorf("a key is in the text: %s", text)
			}
			if n := utf8.RuneCountInString(apiErr.Message); n > maxErrorText {
				t.Errorf("message has %d characters, want at most %d", n, maxErrorText)
			}
			if !utf8.ValidString(text) || strings.Contains(text, "\n") {
				t.Errorf("text is not one valid line: %q", text)
			}
		})
	}
}

func TestErrorTextKeepsPlainMessages(t *testing.T) {
	for _, message := range []string{
		"No agent with that identifier",
		"Bearer token required (iak_ or ias_)",
		"wm_trust_score is not a scope",
		"see https://id.wordmade.world/docs/errors for agent 550e8400-e29b-41d4-a716-446655440000",
	} {
		body, _ := json.Marshal(map[string]string{"error": "some_code", "message": message})
		if got := parseAPIError(body, 400); got.Message != message || got.Code != "some_code" {
			t.Errorf("got %q (%s), want %q", got.Message, got.Code, message)
		}
	}
}
