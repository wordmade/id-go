package idgo

import (
	"errors"
	"fmt"
)

// APIError represents a non-2xx response from the Wordmade ID API.
type APIError struct {
	// StatusCode is the HTTP status code returned by the API.
	StatusCode int `json:"-"`
	// Code is the machine-readable error code (e.g. "agent_not_found").
	Code string `json:"error"`
	// Message is the human-readable error description.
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
