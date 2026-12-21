package tesla

import (
	"errors"
	"fmt"
	"time"
)

var (
	ErrUnauthorized          = errors.New("tesla: unauthorized")
	ErrVehicleNotFound       = errors.New("tesla: vehicle not found")
	ErrVehicleUnavailable    = errors.New("tesla: vehicle unavailable")
	ErrVehicleInService      = errors.New("tesla: vehicle in service")
	ErrVehicleDisconnected   = errors.New("tesla: vehicle disconnected")
	ErrVehicleOffline        = errors.New("tesla: vehicle offline")
	ErrTokenExpired          = errors.New("tesla: token expired")
	ErrStreamingNotSupported = errors.New("tesla: streaming not supported")
)

// RateLimitedError carries the Retry-After duration from a 429 response.
type RateLimitedError struct {
	RetryAfter time.Duration
	Raw        string
}

func (e *RateLimitedError) Error() string {
	if e.RetryAfter > 0 {
		return fmt.Sprintf("tesla: rate limited, retry after %s", e.RetryAfter)
	}
	return fmt.Sprintf("tesla: rate limited (retry-after: %s)", e.Raw)
}

// APIError wraps unexpected HTTP status codes.
type APIError struct {
	StatusCode int
	Body       string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("tesla: unexpected status %d: %s", e.StatusCode, e.Body)
}
