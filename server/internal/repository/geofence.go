package repository

import (
	"context"

	"github.com/skytt/cyberecho/server/internal/model"
)

func (r *Repo) ListGeofences(ctx context.Context) ([]model.Geofence, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id, name, latitude, longitude, radius, billing_type, cost_per_unit, session_fee
		FROM geofences ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var gfs []model.Geofence
	for rows.Next() {
		var g model.Geofence
		if err := rows.Scan(&g.ID, &g.Name, &g.Latitude, &g.Longitude, &g.Radius,
			&g.BillingType, &g.CostPerUnit, &g.SessionFee); err != nil {
			return nil, err
		}
		gfs = append(gfs, g)
	}
	return gfs, rows.Err()
}

func (r *Repo) CreateGeofence(ctx context.Context, g *model.Geofence) (int64, error) {
	var id int64
	err := r.db.QueryRow(ctx, `
		INSERT INTO geofences (name, latitude, longitude, radius, billing_type, cost_per_unit, session_fee)
		VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING id`,
		g.Name, g.Latitude, g.Longitude, g.Radius, g.BillingType, g.CostPerUnit, g.SessionFee,
	).Scan(&id)
	return id, err
}

func (r *Repo) UpdateGeofence(ctx context.Context, g *model.Geofence) error {
	_, err := r.db.Exec(ctx, `
		UPDATE geofences SET name=$2, latitude=$3, longitude=$4, radius=$5,
		       billing_type=$6, cost_per_unit=$7, session_fee=$8
		WHERE id = $1`,
		g.ID, g.Name, g.Latitude, g.Longitude, g.Radius, g.BillingType, g.CostPerUnit, g.SessionFee)
	return err
}

func (r *Repo) DeleteGeofence(ctx context.Context, id int64) error {
	_, err := r.db.Exec(ctx, `DELETE FROM geofences WHERE id = $1`, id)
	return err
}
