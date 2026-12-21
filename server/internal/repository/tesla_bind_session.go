package repository

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/skytt/cyberecho/server/internal/model"
)

func (r *Repo) CreateTeslaBindSession(ctx context.Context, session *model.TeslaBindSession) error {
	_, err := r.db.Exec(ctx, `
		INSERT INTO tesla_bind_sessions (session_id, user_id, region, status, state, code_verifier, redirect_uri, expires_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
		session.SessionID, session.UserID, session.Region, session.Status,
		session.State, session.CodeVerifier, session.RedirectURI, session.ExpiresAt)
	return err
}

func (r *Repo) GetTeslaBindSession(ctx context.Context, sessionID string) (*model.TeslaBindSession, error) {
	return scanTeslaBindSession(r.db.QueryRow(ctx, `
		SELECT id, session_id, user_id, region, status, state, code_verifier, redirect_uri,
		       error_code, error_message, cars_count, expires_at, completed_at, created_at, updated_at
		FROM tesla_bind_sessions
		WHERE session_id = $1`, sessionID))
}

func (r *Repo) GetTeslaBindSessionForUser(ctx context.Context, userID int64, sessionID string) (*model.TeslaBindSession, error) {
	return scanTeslaBindSession(r.db.QueryRow(ctx, `
		SELECT id, session_id, user_id, region, status, state, code_verifier, redirect_uri,
		       error_code, error_message, cars_count, expires_at, completed_at, created_at, updated_at
		FROM tesla_bind_sessions
		WHERE user_id = $1 AND session_id = $2`, userID, sessionID))
}

func (r *Repo) GetTeslaBindSessionByState(ctx context.Context, state string) (*model.TeslaBindSession, error) {
	return scanTeslaBindSession(r.db.QueryRow(ctx, `
		SELECT id, session_id, user_id, region, status, state, code_verifier, redirect_uri,
		       error_code, error_message, cars_count, expires_at, completed_at, created_at, updated_at
		FROM tesla_bind_sessions
		WHERE state = $1`, state))
}

func (r *Repo) MarkTeslaBindSessionBinding(ctx context.Context, id int64) error {
	tag, err := r.db.Exec(ctx, `
		UPDATE tesla_bind_sessions
		SET status = $2,
		    error_code = NULL,
		    error_message = NULL,
		    updated_at = NOW()
		WHERE id = $1 AND status = $3`,
		id, model.TeslaBindSessionStatusBinding, model.TeslaBindSessionStatusAuthorizing)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return fmt.Errorf("bind session state transition not allowed")
	}
	return nil
}

func (r *Repo) MarkTeslaBindSessionSucceeded(ctx context.Context, id int64, carsCount int) error {
	_, err := r.db.Exec(ctx, `
		UPDATE tesla_bind_sessions
		SET status = $2,
		    cars_count = $3,
		    error_code = NULL,
		    error_message = NULL,
		    completed_at = NOW(),
		    updated_at = NOW()
		WHERE id = $1 AND status NOT IN ($4, $5, $6)`,
		id, model.TeslaBindSessionStatusSucceeded, carsCount,
		model.TeslaBindSessionStatusSucceeded, model.TeslaBindSessionStatusFailed, model.TeslaBindSessionStatusExpired)
	return err
}

func (r *Repo) MarkTeslaBindSessionFailed(ctx context.Context, id int64, code, message string) error {
	_, err := r.db.Exec(ctx, `
		UPDATE tesla_bind_sessions
		SET status = $2,
		    error_code = $3,
		    error_message = $4,
		    completed_at = NOW(),
		    updated_at = NOW()
		WHERE id = $1 AND status NOT IN ($5, $6, $7)`,
		id, model.TeslaBindSessionStatusFailed, code, message,
		model.TeslaBindSessionStatusSucceeded, model.TeslaBindSessionStatusFailed, model.TeslaBindSessionStatusExpired)
	return err
}

func (r *Repo) MarkTeslaBindSessionExpired(ctx context.Context, id int64) error {
	_, err := r.db.Exec(ctx, `
		UPDATE tesla_bind_sessions
		SET status = $2,
		    completed_at = COALESCE(completed_at, NOW()),
		    updated_at = NOW()
		WHERE id = $1 AND status NOT IN ($3, $4, $5)`,
		id, model.TeslaBindSessionStatusExpired,
		model.TeslaBindSessionStatusSucceeded, model.TeslaBindSessionStatusFailed, model.TeslaBindSessionStatusExpired)
	return err
}

func scanTeslaBindSession(row pgx.Row) (*model.TeslaBindSession, error) {
	var session model.TeslaBindSession
	err := row.Scan(
		&session.ID,
		&session.SessionID,
		&session.UserID,
		&session.Region,
		&session.Status,
		&session.State,
		&session.CodeVerifier,
		&session.RedirectURI,
		&session.ErrorCode,
		&session.ErrorMessage,
		&session.CarsCount,
		&session.ExpiresAt,
		&session.CompletedAt,
		&session.CreatedAt,
		&session.UpdatedAt,
	)
	return &session, err
}
