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
func classifyError(err error) error {
	var apiErr *APIError
	if !errors.As(err, &apiErr) {
		return err
	}
	switch apiErr.StatusCode {
	case 404:
		return fmt.Errorf("%w: %s", ErrNotFound, apiErr.Message)
	case 401:
		return fmt.Errorf("%w: %s", ErrUnauthorized, apiErr.Message)
	case 403:
		return fmt.Errorf("%w: %s", ErrForbidden, apiErr.Message)
	case 429:
		return fmt.Errorf("%w: %s", ErrRateLimited, apiErr.Message)
	default:
		return err
	}
}
