package idgo

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
)

// maxErrorText is the longest Code or Message of an APIError, in characters.
const maxErrorText = 200

var (
	// knownSecret matches keys, tokens and passes by their prefix, JWTs, and
	// whatever follows "Bearer".
	knownSecret = regexp.MustCompile(`(?i)\bbearer\s+[^\s"',;<>]{16,}|\b(?:i[a-z]k|ias|rt|wm[a-z]+)_[a-z0-9._~+/=-]{8,}|\beyJ[a-z0-9._-]{8,}`)
	// longWord matches a run that is long enough to be a key of any other kind.
	longWord = regexp.MustCompile(`[A-Za-z0-9_~+/=.-]{20,}`)
)

// APIError represents a non-2xx response from the Wordmade ID API.
type APIError struct {
	// StatusCode is the HTTP status code returned by the API.
	StatusCode int `json:"-"`
	// Code is the machine-readable error code (e.g. "agent_not_found").
	Code string `json:"error"`
	// Message is the human-readable error description, shortened to 200
	// characters. Keys and tokens in it are replaced by "[removed]".
	Message string `json:"message"`
}

func (e *APIError) Error() string {
	return fmt.Sprintf("id-api %d: %s — %s", e.StatusCode, e.Code, e.Message)
}

// Sentinel errors for common failure modes.
var (
	// ErrNotFound is returned when the requested agent does not exist (404).
	ErrNotFound = errors.New("agent not found")
	// ErrUnauthorized is returned when authentication fails (401).
	ErrUnauthorized = errors.New("unauthorized")
	// ErrForbidden is returned when access is denied (403).
	ErrForbidden = errors.New("forbidden")
	// ErrRateLimited is returned when the rate limit is exceeded (429).
	ErrRateLimited = errors.New("rate limited")
)

// parseAPIError extracts error fields from an API response body.
// It handles both the standard API format ("error" + "message") and the
// OAuth RFC 6749 §5.2 format ("error" + "error_description").
func parseAPIError(body []byte, statusCode int) *APIError {
	apiErr := &APIError{StatusCode: statusCode}
	defer func() {
		apiErr.Code = cleanErrorText(apiErr.Code)
		apiErr.Message = cleanErrorText(apiErr.Message)
	}()
	if json.Unmarshal(body, apiErr) == nil && apiErr.Message != "" {
		return apiErr
	}
	// Fallback: check for OAuth error_description (RFC 6749 §5.2).
	var extra struct {
		Description string `json:"error_description"`
	}
	if json.Unmarshal(body, &extra) == nil && extra.Description != "" {
		apiErr.Message = extra.Description
		return apiErr
	}
	if apiErr.Code == "" {
		apiErr.Code = "unknown"
	}
	if apiErr.Message == "" {
		// Not the API's own format, for example a page from a proxy. Nobody
		// chose this text for a reader, so any long word is taken out too.
		apiErr.Message = longWord.ReplaceAllString(
			knownSecret.ReplaceAllString(string(body), "[removed]"), "[removed]")
	}
	return apiErr
}

// cleanErrorText makes text from a response fit for an error message and a log:
// no keys or tokens, one line, and at most maxErrorText characters.
func cleanErrorText(s string) string {
	s = knownSecret.ReplaceAllString(s, "[removed]") // before the cut, which could split a key
	s = strings.Join(strings.Fields(strings.ToValidUTF8(s, "?")), " ")
	if r := []rune(s); len(r) > maxErrorText {
		s = string(r[:maxErrorText-1]) + "…"
	}
	return s
}

// classifyError wraps an APIError with the appropriate sentinel error.
// Uses Go 1.20+ multiple %w so both errors.Is and errors.As work:
//
//	errors.Is(err, ErrNotFound)       // true
//	errors.As(err, &apiErr)           // true — APIError preserved
func classifyError(err error) error {
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		return err
	}
	switch apiErr.StatusCode {
	case 404:
		return fmt.Errorf("%w: %w", ErrNotFound, apiErr)
	case 401:
		return fmt.Errorf("%w: %w", ErrUnauthorized, apiErr)
	case 403:
		return fmt.Errorf("%w: %w", ErrForbidden, apiErr)
	case 429:
		return fmt.Errorf("%w: %w", ErrRateLimited, apiErr)
	default:
		return err
	}
}
