package repository

import (
	"context"

	"github.com/jackc/pgx/v5"

	"github.com/skytt/cyberecho/server/internal/model"
)

// DriveWithoutAddress is a drive missing one or both address IDs, with its
// start/end position coordinates for geocoding.
type DriveWithoutAddress struct {
	DriveID                            int64
	StartLat, StartLng, EndLat, EndLng float64
}

// ChargingWithoutAddress is a charging process missing an address ID.
type ChargingWithoutAddress struct {
	ChargingProcessID int64
	Lat, Lng          float64
}

// FindAddressByCoords returns the ID of an existing address matching the given
// coordinates (rounded to dedup precision). Returns 0 if not found.
func (r *Repo) FindAddressByCoords(ctx context.Context, lat, lng float64) (int64, error) {
	var id int64
	err := r.db.QueryRow(ctx, `
		SELECT id FROM addresses
		WHERE ROUND(latitude::numeric, 4) = ROUND($1::numeric, 4)
		  AND ROUND(longitude::numeric, 4) = ROUND($2::numeric, 4)
		LIMIT 1`, lat, lng,
	).Scan(&id)
	if err == pgx.ErrNoRows {
		return 0, nil
	}
	return id, err
}

// UpsertAddress inserts a new address or returns the existing one matched by
// rounded coordinates (~11m dedup precision).
func (r *Repo) UpsertAddress(ctx context.Context, addr *model.Address) (int64, error) {
	var id int64
	err := r.db.QueryRow(ctx, `
		INSERT INTO addresses (display_name, latitude, longitude, name, house_number,
			road, neighbourhood, city, county, postcode, state, state_district, country)
		VALUES ($1, ROUND($2::numeric, 4), ROUND($3::numeric, 4), $4, $5, $6, $7, $8, $9, $10, $11, $12, $13)
		ON CONFLICT (ROUND(latitude::numeric, 4), ROUND(longitude::numeric, 4))
		DO UPDATE SET
			display_name = COALESCE(EXCLUDED.display_name, addresses.display_name),
			name = COALESCE(EXCLUDED.name, addresses.name)
		RETURNING id`,
		addr.DisplayName, addr.Latitude, addr.Longitude,
		addr.Name, addr.HouseNumber, addr.Road, addr.Neighbourhood,
		addr.City, addr.County, addr.Postcode,
		addr.State, addr.StateDistrict, addr.Country,
	).Scan(&id)
	return id, err
}

// SetDriveAddresses sets start and/or end address IDs on a drive.
// nil values are ignored (existing values preserved via COALESCE).
func (r *Repo) SetDriveAddresses(ctx context.Context, driveID int64, startAddrID, endAddrID *int64) error {
	_, err := r.db.Exec(ctx, `
		UPDATE drives SET
			start_address_id = COALESCE($2, start_address_id),
			end_address_id   = COALESCE($3, end_address_id)
		WHERE id = $1`, driveID, startAddrID, endAddrID)
	return err
}

// SetChargingProcessAddress sets the address ID on a charging process.
func (r *Repo) SetChargingProcessAddress(ctx context.Context, cpID int64, addrID int64) error {
	_, err := r.db.Exec(ctx, `
		UPDATE charging_processes SET address_id = $2
		WHERE id = $1`, cpID, addrID)
	return err
}

// DrivePositionCoords returns the start and end coordinates of a drive.
func (r *Repo) DrivePositionCoords(ctx context.Context, driveID int64) (startLat, startLng, endLat, endLng float64, err error) {
	err = r.db.QueryRow(ctx, `
		SELECT
			sp.latitude, sp.longitude,
			ep.latitude, ep.longitude
		FROM drives d
		JOIN positions sp ON sp.id = d.start_position_id
		JOIN positions ep ON ep.id = d.end_position_id
		WHERE d.id = $1`, driveID,
	).Scan(&startLat, &startLng, &endLat, &endLng)
	return
}

// ChargingProcessCoords returns the coordinates of a charging process.
func (r *Repo) ChargingProcessCoords(ctx context.Context, cpID int64) (lat, lng float64, err error) {
	err = r.db.QueryRow(ctx, `
		SELECT p.latitude, p.longitude
		FROM charging_processes cp
		JOIN positions p ON p.id = cp.position_id
		WHERE cp.id = $1`, cpID,
	).Scan(&lat, &lng)
	return
}

// DrivesWithoutAddress returns all drives missing at least one address.
func (r *Repo) DrivesWithoutAddress(ctx context.Context) ([]DriveWithoutAddress, error) {
	rows, err := r.db.Query(ctx, `
		SELECT d.id, sp.latitude, sp.longitude, ep.latitude, ep.longitude
		FROM drives d
		JOIN positions sp ON sp.id = d.start_position_id
		JOIN positions ep ON ep.id = d.end_position_id
		WHERE d.start_address_id IS NULL OR d.end_address_id IS NULL
		ORDER BY d.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (DriveWithoutAddress, error) {
		var d DriveWithoutAddress
		err := row.Scan(&d.DriveID, &d.StartLat, &d.StartLng, &d.EndLat, &d.EndLng)
		return d, err
	})
}

// ChargingProcessesWithoutAddress returns all charging processes missing an address.
func (r *Repo) ChargingProcessesWithoutAddress(ctx context.Context) ([]ChargingWithoutAddress, error) {
	rows, err := r.db.Query(ctx, `
		SELECT cp.id, p.latitude, p.longitude
		FROM charging_processes cp
		JOIN positions p ON p.id = cp.position_id
		WHERE cp.address_id IS NULL
		ORDER BY cp.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (ChargingWithoutAddress, error) {
		var c ChargingWithoutAddress
		err := row.Scan(&c.ChargingProcessID, &c.Lat, &c.Lng)
		return c, err
	})
}
