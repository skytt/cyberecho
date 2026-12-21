package repository

import (
	"context"
	"time"
)

func (r *Repo) StartUpdate(ctx context.Context, carID int64, date time.Time, version string) (int64, error) {
	var id int64
	err := r.db.QueryRow(ctx, `
		INSERT INTO updates (car_id, start_date, version) VALUES ($1, $2, $3) RETURNING id`,
		carID, date, version).Scan(&id)
	return id, err
}

func (r *Repo) FinishUpdate(ctx context.Context, id int64, date time.Time) error {
	_, err := r.db.Exec(ctx, `UPDATE updates SET end_date = $2 WHERE id = $1`, id, date)
	return err
}

func (r *Repo) GetLatestVersion(ctx context.Context, carID int64) (string, error) {
	var version string
	err := r.db.QueryRow(ctx, `
		SELECT split_part(version, ' ', 1)
		FROM updates WHERE car_id = $1
		ORDER BY start_date DESC LIMIT 1`, carID).Scan(&version)
	return version, err
}
