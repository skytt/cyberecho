package repository

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
)

// OpenDrive returns the ID of an unclosed drive for the car, or 0 if none.
func (r *Repo) OpenDrive(ctx context.Context, carID int64) (int64, error) {
	var id int64
	err := r.db.QueryRow(ctx,
		`SELECT id FROM drives WHERE car_id = $1 AND end_date IS NULL ORDER BY start_date DESC LIMIT 1`,
		carID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil
	}
	return id, err
}

// OpenChargingProcess returns the ID of an unclosed charging process for the car, or 0 if none.
func (r *Repo) OpenChargingProcess(ctx context.Context, carID int64) (int64, error) {
	var id int64
	err := r.db.QueryRow(ctx,
		`SELECT id FROM charging_processes WHERE car_id = $1 AND end_date IS NULL ORDER BY start_date DESC LIMIT 1`,
		carID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil
	}
	return id, err
}

// OpenState returns the ID and state string of an unclosed state record, or (0, "") if none.
func (r *Repo) OpenState(ctx context.Context, carID int64) (int64, string, error) {
	var id int64
	var state string
	err := r.db.QueryRow(ctx,
		`SELECT id, state FROM states WHERE car_id = $1 AND end_date IS NULL ORDER BY start_date DESC LIMIT 1`,
		carID).Scan(&id, &state)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, "", nil
	}
	return id, state, err
}

// OpenUpdate returns the ID of an unclosed update for the car, or 0 if none.
func (r *Repo) OpenUpdate(ctx context.Context, carID int64) (int64, error) {
	var id int64
	err := r.db.QueryRow(ctx,
		`SELECT id FROM updates WHERE car_id = $1 AND end_date IS NULL ORDER BY start_date DESC LIMIT 1`,
		carID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, nil
	}
	return id, err
}
