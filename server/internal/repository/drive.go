package repository

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/skytt/cyberecho/server/internal/model"
)

func (r *Repo) StartDrive(ctx context.Context, carID int64, date time.Time) (int64, error) {
	var id int64
	err := r.db.QueryRow(ctx, `
		WITH existing AS (
			SELECT id
			FROM drives
			WHERE car_id = $1 AND end_date IS NULL
			ORDER BY start_date DESC
			LIMIT 1
		), inserted AS (
			INSERT INTO drives (car_id, start_date)
			SELECT $1, $2
			WHERE NOT EXISTS (SELECT 1 FROM existing)
			RETURNING id
		)
		SELECT id FROM inserted
		UNION ALL
		SELECT id FROM existing
		LIMIT 1`,
		carID, date).Scan(&id)
	return id, err
}

// ReopenRecentDrive checks for a recently-closed drive (within mergeWindow)
// and reopens it by clearing end-of-drive data. Returns the drive ID if
// reopened, or 0 if no recent drive qualifies.
func (r *Repo) ReopenRecentDrive(ctx context.Context, carID int64, now time.Time, mergeWindow time.Duration) (int64, error) {
	cutoff := now.Add(-mergeWindow)
	var id int64
	err := r.db.QueryRow(ctx, `
		UPDATE drives SET
			end_date = NULL,
			end_position_id = NULL,
			end_address_id = NULL,
			distance = NULL,
			duration_min = NULL,
			speed_max = NULL,
			power_max = NULL,
			power_min = NULL,
			outside_temp_avg = NULL,
			inside_temp_avg = NULL,
			end_km = NULL,
			end_ideal_range_km = NULL,
			end_rated_range_km = NULL
		WHERE id = (
			SELECT id FROM drives
			WHERE car_id = $1
				AND end_date IS NOT NULL
				AND end_date >= $2
			ORDER BY end_date DESC
			LIMIT 1
		)
		RETURNING id`,
		carID, cutoff).Scan(&id)
	if err == pgx.ErrNoRows {
		return 0, nil
	}
	return id, err
}

// CloseDrive aggregates stats from positions and finalizes the drive.
func (r *Repo) CloseDrive(ctx context.Context, driveID int64) error {
	_, err := r.db.Exec(ctx, `
		UPDATE drives SET
			end_date = sub.end_date,
			start_position_id = sub.start_pos,
			end_position_id = sub.end_pos,
			distance = sub.distance,
			duration_min = EXTRACT(EPOCH FROM (sub.end_date - sub.start_date))::int / 60,
			speed_max = sub.speed_max,
			power_max = sub.power_max,
			power_min = sub.power_min,
			outside_temp_avg = sub.outside_temp_avg,
			inside_temp_avg = sub.inside_temp_avg,
			start_km = sub.start_km,
			end_km = sub.end_km,
			start_ideal_range_km = sub.start_ideal,
			end_ideal_range_km = sub.end_ideal,
			start_rated_range_km = sub.start_rated,
			end_rated_range_km = sub.end_rated
		FROM (
			SELECT
				MAX(date) AS end_date,
				(SELECT date FROM positions WHERE drive_id = $1 ORDER BY date ASC LIMIT 1) AS start_date,
				(SELECT id FROM positions WHERE drive_id = $1 ORDER BY date ASC LIMIT 1) AS start_pos,
				(SELECT id FROM positions WHERE drive_id = $1 ORDER BY date DESC LIMIT 1) AS end_pos,
				MAX(odometer) - MIN(odometer) AS distance,
				MAX(speed) AS speed_max,
				MAX(power) AS power_max,
				MIN(power) AS power_min,
				AVG(outside_temp) AS outside_temp_avg,
				AVG(inside_temp) AS inside_temp_avg,
				(SELECT odometer FROM positions WHERE drive_id = $1 ORDER BY date ASC LIMIT 1) AS start_km,
				(SELECT odometer FROM positions WHERE drive_id = $1 ORDER BY date DESC LIMIT 1) AS end_km,
				(SELECT ideal_battery_range_km FROM positions WHERE drive_id = $1 ORDER BY date ASC LIMIT 1) AS start_ideal,
				(SELECT ideal_battery_range_km FROM positions WHERE drive_id = $1 ORDER BY date DESC LIMIT 1) AS end_ideal,
				(SELECT rated_battery_range_km FROM positions WHERE drive_id = $1 ORDER BY date ASC LIMIT 1) AS start_rated,
				(SELECT rated_battery_range_km FROM positions WHERE drive_id = $1 ORDER BY date DESC LIMIT 1) AS end_rated
			FROM positions WHERE drive_id = $1
		) sub
		WHERE drives.id = $1`, driveID)
	return err
}

func (r *Repo) ListDrives(ctx context.Context, carID int64, limit, offset int) ([]model.Drive, int, error) {
	var total int
	err := r.db.QueryRow(ctx, `SELECT COUNT(*) FROM drives WHERE car_id = $1`, carID).Scan(&total)
	if err != nil {
		return nil, 0, err
	}

	rows, err := r.db.Query(ctx, `
		SELECT d.id, d.car_id, d.start_date, d.end_date,
		       d.distance, d.duration_min, d.speed_max, d.power_max, d.power_min,
		       d.outside_temp_avg, d.inside_temp_avg, d.start_km, d.end_km,
		       d.start_ideal_range_km, d.end_ideal_range_km,
		       d.start_rated_range_km, d.end_rated_range_km,
		       COALESCE(sa.display_name, '') AS start_address,
		       COALESCE(ea.display_name, '') AS end_address,
		       sp.battery_level AS start_battery_level,
		       ep.battery_level AS end_battery_level,
		       (d.start_rated_range_km - d.end_rated_range_km) * c.efficiency AS energy_used_kwh
		FROM drives d
		LEFT JOIN addresses sa ON sa.id = d.start_address_id
		LEFT JOIN addresses ea ON ea.id = d.end_address_id
		LEFT JOIN positions sp ON sp.id = d.start_position_id
		LEFT JOIN positions ep ON ep.id = d.end_position_id
		LEFT JOIN cars c ON c.id = d.car_id
		WHERE d.car_id = $1
		ORDER BY d.start_date DESC
		LIMIT $2 OFFSET $3`, carID, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var drives []model.Drive
	for rows.Next() {
		var d model.Drive
		if err := rows.Scan(&d.ID, &d.CarID, &d.StartDate, &d.EndDate,
			&d.Distance, &d.DurationMin, &d.SpeedMax, &d.PowerMax, &d.PowerMin,
			&d.OutsideTempAvg, &d.InsideTempAvg, &d.StartKm, &d.EndKm,
			&d.StartIdealRangeKm, &d.EndIdealRangeKm,
			&d.StartRatedRangeKm, &d.EndRatedRangeKm,
			&d.StartAddress, &d.EndAddress,
			&d.StartBatteryLevel, &d.EndBatteryLevel,
			&d.EnergyUsedKWh); err != nil {
			return nil, 0, err
		}
		drives = append(drives, d)
	}
	return drives, total, rows.Err()
}

// GetDriveSpeedHistogram returns speed distribution buckets (10 km/h steps)
// with elapsed time percentage and absolute seconds, matching TeslaMate's panel.
func (r *Repo) GetDriveSpeedHistogram(ctx context.Context, driveID int64) ([]model.SpeedHistogramBucket, error) {
	rows, err := r.db.Query(ctx, `
		SELECT
			speed_section AS speed_kmh,
			SUM(seconds_elapsed) * 100 / NULLIF(MAX(duration), 0) AS elapsed_pct,
			SUM(seconds_elapsed) AS time_sec
		FROM (
			SELECT
				ROUND(p.speed::numeric / 10, 0) * 10 AS speed_section,
				EXTRACT(EPOCH FROM (LEAD(p.date) OVER (ORDER BY p.date) - p.date)) AS seconds_elapsed,
				EXTRACT(EPOCH FROM (d.end_date - d.start_date)) AS duration
			FROM drives d
			INNER JOIN positions p ON p.drive_id = d.id
			WHERE d.id = $1
		) AS drivedata
		WHERE speed_section > 0
		GROUP BY 1
		ORDER BY 1`, driveID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var buckets []model.SpeedHistogramBucket
	for rows.Next() {
		var b model.SpeedHistogramBucket
		if err := rows.Scan(&b.SpeedKmh, &b.ElapsedPct, &b.TimeSec); err != nil {
			return nil, err
		}
		buckets = append(buckets, b)
	}
	return buckets, rows.Err()
}

// GetDriveSpeedAvg returns the average speed (km/h) for a drive.
func (r *Repo) GetDriveSpeedAvg(ctx context.Context, driveID int64) (*float64, error) {
	var avg *float64
	err := r.db.QueryRow(ctx, `
		SELECT AVG(speed)::double precision
		FROM positions
		WHERE drive_id = $1 AND speed IS NOT NULL`, driveID).Scan(&avg)
	if err != nil {
		return nil, err
	}
	return avg, nil
}

func (r *Repo) GetDrive(ctx context.Context, carID, driveID int64) (*model.Drive, error) {
	var d model.Drive
	err := r.db.QueryRow(ctx, `
		SELECT d.id, d.car_id, d.start_date, d.end_date,
		       d.distance, d.duration_min, d.speed_max, d.power_max, d.power_min,
		       d.outside_temp_avg, d.inside_temp_avg, d.start_km, d.end_km,
		       d.start_ideal_range_km, d.end_ideal_range_km,
		       d.start_rated_range_km, d.end_rated_range_km,
		       COALESCE(sa.display_name, '') AS start_address,
		       COALESCE(ea.display_name, '') AS end_address,
		       sp.battery_level AS start_battery_level,
		       ep.battery_level AS end_battery_level,
		       (d.start_rated_range_km - d.end_rated_range_km) * c.efficiency AS energy_used_kwh
		FROM drives d
		LEFT JOIN addresses sa ON sa.id = d.start_address_id
		LEFT JOIN addresses ea ON ea.id = d.end_address_id
		LEFT JOIN positions sp ON sp.id = d.start_position_id
		LEFT JOIN positions ep ON ep.id = d.end_position_id
		LEFT JOIN cars c ON c.id = d.car_id
		WHERE d.id = $2 AND d.car_id = $1`, carID, driveID,
	).Scan(&d.ID, &d.CarID, &d.StartDate, &d.EndDate,
		&d.Distance, &d.DurationMin, &d.SpeedMax, &d.PowerMax, &d.PowerMin,
		&d.OutsideTempAvg, &d.InsideTempAvg, &d.StartKm, &d.EndKm,
		&d.StartIdealRangeKm, &d.EndIdealRangeKm,
		&d.StartRatedRangeKm, &d.EndRatedRangeKm,
		&d.StartAddress, &d.EndAddress,
		&d.StartBatteryLevel, &d.EndBatteryLevel,
		&d.EnergyUsedKWh)
	return &d, err
}
