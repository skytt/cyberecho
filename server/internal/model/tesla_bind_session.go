package model

import "time"

const (
	TeslaBindSessionStatusCreated     = "created"
	TeslaBindSessionStatusAuthorizing = "authorizing"
	TeslaBindSessionStatusBinding     = "binding"
	TeslaBindSessionStatusSucceeded   = "succeeded"
	TeslaBindSessionStatusFailed      = "failed"
	TeslaBindSessionStatusExpired     = "expired"
)

// TeslaBindSession tracks an external-browser Tesla OAuth binding flow.
type TeslaBindSession struct {
	ID           int64      `json:"id" db:"id"`
	SessionID    string     `json:"session_id" db:"session_id"`
	UserID       int64      `json:"user_id" db:"user_id"`
	Region       string     `json:"region" db:"region"`
	Status       string     `json:"status" db:"status"`
	State        *string    `json:"state,omitempty" db:"state"`
	CodeVerifier *string    `json:"-" db:"code_verifier"`
	RedirectURI  *string    `json:"redirect_uri,omitempty" db:"redirect_uri"`
	ErrorCode    *string    `json:"error_code,omitempty" db:"error_code"`
	ErrorMessage *string    `json:"error_message,omitempty" db:"error_message"`
	CarsCount    int        `json:"cars_count" db:"cars_count"`
	ExpiresAt    time.Time  `json:"expires_at" db:"expires_at"`
	CompletedAt  *time.Time `json:"completed_at,omitempty" db:"completed_at"`
	CreatedAt    time.Time  `json:"created_at" db:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at" db:"updated_at"`
}

// IsFinal reports whether the bind session has reached a terminal state.
func (s *TeslaBindSession) IsFinal() bool {
	switch s.Status {
	case TeslaBindSessionStatusSucceeded, TeslaBindSessionStatusFailed, TeslaBindSessionStatusExpired:
		return true
	default:
		return false
	}
}
