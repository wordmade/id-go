package idgo

import (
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
