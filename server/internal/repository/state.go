package repository

import (
	"context"
	"time"

	"github.com/skytt/cyberecho/server/internal/model"
)

func (r *Repo) StartState(ctx context.Context, carID int64, state string, date time.Time) (int64, error) {
	var id int64
	err := r.db.QueryRow(ctx, `
		INSERT INTO states (car_id, state, start_date) VALUES ($1, $2, $3) RETURNING id`,
		carID, state, date).Scan(&id)
	return id, err
}

func (r *Repo) CloseState(ctx context.Context, id int64, date time.Time) error {
	_, err := r.db.Exec(ctx, `UPDATE states SET end_date = $2 WHERE id = $1`, id, date)
	return err
}

func (r *Repo) GetLatestState(ctx context.Context, carID int64) (*model.State, error) {
	var s model.State
	err := r.db.QueryRow(ctx, `
		SELECT id, car_id, state, start_date, end_date
		FROM states WHERE car_id = $1
		ORDER BY start_date DESC LIMIT 1`, carID,
	).Scan(&s.ID, &s.CarID, &s.State, &s.StartDate, &s.EndDate)
	return &s, err
}

type DisplayState struct {
	State string
	Since time.Time
}

// GetDisplayState returns the user-facing state and when it started.
// Driving/charging/updating are inferred from unclosed process rows;
// otherwise falls back to the states table.
func (r *Repo) GetDisplayState(ctx context.Context, carID int64) DisplayState {
	var ds DisplayState
	_ = r.db.QueryRow(ctx, `
		SELECT state, since FROM (
			SELECT 'driving'  AS state, start_date AS since FROM drives WHERE car_id=$1 AND end_date IS NULL
			UNION ALL
			SELECT 'charging' AS state, start_date AS since FROM charging_processes WHERE car_id=$1 AND end_date IS NULL
			UNION ALL
			SELECT 'updating' AS state, start_date AS since FROM updates WHERE car_id=$1 AND end_date IS NULL
		) active ORDER BY since DESC LIMIT 1`, carID,
	).Scan(&ds.State, &ds.Since)

	if ds.State == "" {
		_ = r.db.QueryRow(ctx, `
			SELECT COALESCE(state, 'offline'), start_date
			FROM states WHERE car_id = $1
			ORDER BY start_date DESC LIMIT 1`, carID,
		).Scan(&ds.State, &ds.Since)
		if ds.State == "" {
			ds.State = "offline"
		}
	}
	return ds
}
