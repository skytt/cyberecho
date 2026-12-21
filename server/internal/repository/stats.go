package repository

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

type BatteryHealthPoint struct {
	Date         string  `json:"date"`
	Odometer     float64 `json:"odometer"`
	EstimatedKWh float64 `json:"estimated_kwh"`
}

func (r *Repo) BatteryHealth(ctx context.Context, carID int64, lfp bool) ([]BatteryHealthPoint, error) {
	var rows pgx.Rows
	var err error

	if lfp {
		// LFP: charge-delta using settled SOC from charging_processes
		// (avoids DC fast-charge voltage-inflated SOC from charges table).
		// Per-session first, then aggregated by date.
		rows, err = r.db.Query(ctx, `
			SELECT AVG(odometer), AVG(estimated_kwh), date FROM (
				SELECT
					p.odometer AS odometer,
					100.0 * cp.charge_energy_added
						/ GREATEST(1, cp.end_battery_level - cp.start_battery_level) AS estimated_kwh,
					to_char(cp.end_date, 'YYYY-MM-DD') AS date
				FROM charging_processes cp
				JOIN positions p ON p.id = cp.position_id
				JOIN cars ON cars.id = cp.car_id
				WHERE cp.car_id = $1
					AND cp.end_date IS NOT NULL
					AND cp.charge_energy_added >= cars.efficiency
					AND cp.start_battery_level IS NOT NULL
					AND cp.end_battery_level IS NOT NULL
					AND cp.end_battery_level - cp.start_battery_level >= 10
			) per_session
			GROUP BY date
			ORDER BY date`, carID)
	} else {
		// NCM: rated_range method — capacity = rated_range * efficiency * 100 / battery_level
		rows, err = r.db.Query(ctx, `
			SELECT
				AVG(p.odometer) AS odometer,
				AVG(c.rated_battery_range_km * cars.efficiency * 100 / c.battery_level) AS estimated_kwh,
				to_char(cp.end_date, 'YYYY-MM-DD') AS date
			FROM charging_processes cp
			JOIN (
				SELECT charging_process_id, MAX(date) as date
				FROM charges WHERE battery_level > 0
				GROUP BY charging_process_id
			) AS last_charges ON cp.id = last_charges.charging_process_id
			JOIN charges c ON c.charging_process_id = cp.id AND c.date = last_charges.date
			JOIN positions p ON p.id = cp.position_id
			JOIN cars ON cars.id = cp.car_id
			WHERE cp.car_id = $1
				AND cp.end_date IS NOT NULL
				AND cp.charge_energy_added >= cars.efficiency
			GROUP BY to_char(cp.end_date, 'YYYY-MM-DD')
			ORDER BY date`, carID)
	}
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var points []BatteryHealthPoint
	for rows.Next() {
		var p BatteryHealthPoint
		if err := rows.Scan(&p.Odometer, &p.EstimatedKWh, &p.Date); err != nil {
			return nil, err
		}
		points = append(points, p)
	}
	return points, rows.Err()
}

type EfficiencyStats struct {
	ConsumptionPerKm float64 `json:"consumption_per_km"`
}

func (r *Repo) Efficiency(ctx context.Context, carID int64) (*EfficiencyStats, error) {
	var s EfficiencyStats
	err := r.db.QueryRow(ctx, `
		SELECT
			COALESCE(
				SUM((start_rated_range_km - end_rated_range_km) * cars.efficiency)
				/ NULLIF(SUM(distance), 0) * 1000,
				0
			) AS consumption_per_km
		FROM drives
		JOIN cars ON cars.id = drives.car_id
		WHERE car_id = $1
			AND distance IS NOT NULL
			AND start_rated_range_km - end_rated_range_km >= 0.1`, carID,
	).Scan(&s.ConsumptionPerKm)
	return &s, err
}

type MileageStat struct {
	Month    string  `json:"month"`
	Distance float64 `json:"distance"`
}

func (r *Repo) MileageByMonth(ctx context.Context, carID int64) ([]MileageStat, error) {
	rows, err := r.db.Query(ctx, `
		SELECT to_char(start_date, 'YYYY-MM') AS month, COALESCE(SUM(distance), 0) AS distance
		FROM drives
		WHERE car_id = $1 AND distance IS NOT NULL
		GROUP BY 1
		ORDER BY 1`, carID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var stats []MileageStat
	for rows.Next() {
		var s MileageStat
		if err := rows.Scan(&s.Month, &s.Distance); err != nil {
			return nil, err
		}
		stats = append(stats, s)
	}
	return stats, rows.Err()
}

type OverviewStats struct {
	TotalDrives    int     `json:"total_drives"`
	TotalDistance  float64 `json:"total_distance"`
	TotalCharges   int     `json:"total_charges"`
	TotalEnergy    float64 `json:"total_energy"`
	CurrentOdo     float64 `json:"current_odometer"`
	DaysSinceFirst int     `json:"days_since_first"`
}

func (r *Repo) Overview(ctx context.Context, carID int64) (*OverviewStats, error) {
	var s OverviewStats
	err := r.db.QueryRow(ctx, `
		SELECT
			(SELECT COUNT(*) FROM drives WHERE car_id = $1),
			(SELECT COALESCE(SUM(distance), 0) FROM drives WHERE car_id = $1),
			(SELECT COUNT(*) FROM charging_processes WHERE car_id = $1),
			(SELECT COALESCE(SUM(charge_energy_added), 0) FROM charging_processes WHERE car_id = $1),
			(SELECT COALESCE(odometer, 0) FROM positions WHERE car_id = $1 ORDER BY date DESC LIMIT 1),
			COALESCE((SELECT EXTRACT(EPOCH FROM NOW() - MIN(start_date))::int / 86400
			          FROM drives WHERE car_id = $1), 0)`,
		carID,
	).Scan(&s.TotalDrives, &s.TotalDistance, &s.TotalCharges, &s.TotalEnergy, &s.CurrentOdo, &s.DaysSinceFirst)
	return &s, err
}

type DriveRangeStats struct {
	DriveCount            int     `json:"drive_count"`
	TotalDistanceKm       float64 `json:"total_distance_km"`
	TotalDurationMin      int     `json:"total_duration_min"`
	TotalEnergyUsedKWh    float64 `json:"total_energy_used_kwh"`
	AvgConsumptionWhPerKm float64 `json:"avg_consumption_wh_per_km"`

	// Full-mode only fields (zero-valued when brief)
	PeakPowerKW          int     `json:"peak_power_kw,omitempty"`
	AvgPowerKW           float64 `json:"avg_power_kw,omitempty"`
	ChargeCount          int     `json:"charge_count,omitempty"`
	ChargeEnergyAddedKWh float64 `json:"charge_energy_added_kwh,omitempty"`
}

// DriveRangeStatsBrief returns core drive aggregates over [from, to).
// Only touches the drives table — fast for any date range.
func (r *Repo) DriveRangeStatsBrief(ctx context.Context, carID int64, from, to time.Time) (*DriveRangeStats, error) {
	var s DriveRangeStats
	err := r.db.QueryRow(ctx, `
		SELECT
			COALESCE((
				SELECT COUNT(*)
				FROM drives
				WHERE car_id = $1 AND start_date >= $2 AND start_date < $3
					AND end_date IS NOT NULL
			), 0),
			COALESCE((
				SELECT SUM(distance)
				FROM drives
				WHERE car_id = $1 AND start_date >= $2 AND start_date < $3
					AND end_date IS NOT NULL AND distance IS NOT NULL
			), 0),
			COALESCE((
				SELECT SUM(duration_min)
				FROM drives
				WHERE car_id = $1 AND start_date >= $2 AND start_date < $3
					AND end_date IS NOT NULL
			), 0),
			COALESCE((
				SELECT SUM((d.start_rated_range_km - d.end_rated_range_km) * c.efficiency)
				FROM drives d
				JOIN cars c ON c.id = d.car_id
				WHERE d.car_id = $1 AND d.start_date >= $2 AND d.start_date < $3
					AND d.end_date IS NOT NULL
					AND d.start_rated_range_km IS NOT NULL
					AND d.end_rated_range_km IS NOT NULL
			), 0)`,
		carID, from, to,
	).Scan(&s.DriveCount, &s.TotalDistanceKm, &s.TotalDurationMin, &s.TotalEnergyUsedKWh)
	if err != nil {
		return nil, err
	}
	if s.TotalDistanceKm > 0 {
		s.AvgConsumptionWhPerKm = s.TotalEnergyUsedKWh / s.TotalDistanceKm * 1000
	}
	return &s, nil
}

// DriveRangeStatsFull returns comprehensive driving, charging, and power
// statistics over [from, to). Includes position-level power queries
// which may be slower for large ranges.
func (r *Repo) DriveRangeStatsFull(ctx context.Context, carID int64, from, to time.Time) (*DriveRangeStats, error) {
	s, err := r.DriveRangeStatsBrief(ctx, carID, from, to)
	if err != nil {
		return nil, err
	}

	err = r.db.QueryRow(ctx, `
		SELECT
			COALESCE((
				SELECT MAX(power_max)
				FROM drives
				WHERE car_id = $1 AND start_date >= $2 AND start_date < $3
					AND end_date IS NOT NULL
			), 0),
			COALESCE((
				SELECT AVG(p.power)::float8
				FROM positions p
				WHERE p.car_id = $1 AND p.drive_id IS NOT NULL
					AND p.date >= $2 AND p.date < $3
					AND p.power IS NOT NULL
			), 0),
			COALESCE((
				SELECT COUNT(*)
				FROM charging_processes
				WHERE car_id = $1 AND start_date >= $2 AND start_date < $3
			), 0),
			COALESCE((
				SELECT SUM(charge_energy_added)
				FROM charging_processes
				WHERE car_id = $1 AND start_date >= $2 AND start_date < $3
					AND charge_energy_added IS NOT NULL
			), 0)`,
		carID, from, to,
	).Scan(&s.PeakPowerKW, &s.AvgPowerKW, &s.ChargeCount, &s.ChargeEnergyAddedKWh)
	if err != nil {
		return s, err
	}

	return s, nil
}

type DriveStatBucket struct {
	SpeedBucket  int     `json:"speed"`
	Percentage   float64 `json:"pct"`
	TotalSeconds float64 `json:"total_seconds"`
}

func (r *Repo) DriveSpeedDistribution(ctx context.Context, carID int64, from, to time.Time) ([]DriveStatBucket, error) {
	rows, err := r.db.Query(ctx, `
		WITH drivedata AS (
			SELECT
				ROUND(p.speed::numeric / 10, 0) * 10 AS speed_bucket,
				EXTRACT(EPOCH FROM (
					LEAD(p.date) OVER (PARTITION BY p.drive_id ORDER BY p.date) - p.date
				)) AS seconds_elapsed
			FROM positions p
			WHERE p.car_id = $1
				AND p.date BETWEEN $2 AND $3
				AND p.ideal_battery_range_km IS NOT NULL
		)
		SELECT
			speed_bucket::int AS speed,
			SUM(seconds_elapsed) * 100 / SUM(SUM(seconds_elapsed)) OVER () AS pct,
			SUM(seconds_elapsed) AS total_seconds
		FROM drivedata
		WHERE speed_bucket > 0
		GROUP BY speed_bucket
		ORDER BY speed_bucket`, carID, from, to)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var buckets []DriveStatBucket
	for rows.Next() {
		var b DriveStatBucket
		if err := rows.Scan(&b.SpeedBucket, &b.Percentage, &b.TotalSeconds); err != nil {
			return nil, err
		}
		buckets = append(buckets, b)
	}
	return buckets, rows.Err()
}

type ChargeRangeStats struct {
	ChargeCount    int     `json:"charge_count"`
	TotalEnergyKWh float64 `json:"total_energy_kwh"`
	TotalCost      float64 `json:"total_cost"`
	ACCount        int     `json:"ac_count"`
	ACEnergyKWh    float64 `json:"ac_energy_kwh"`
	ACDurationMin  int     `json:"ac_duration_min"`
	DCCount        int     `json:"dc_count"`
	DCEnergyKWh    float64 `json:"dc_energy_kwh"`
	DCDurationMin  int     `json:"dc_duration_min"`
}

// SinceLastCharge holds distance and energy consumption since the most recent charge.
type SinceLastCharge struct {
	KmSinceLastCharge           float64  `json:"km_since_last_charge"`
	EnergyUsedSinceLastKWh      *float64 `json:"energy_used_since_last_kwh,omitempty"`
	ConsumptionSinceLastWhPerKm *float64 `json:"consumption_since_last_wh_per_km,omitempty"`
}

// ChargeRangeStats returns charging statistics over [from, to),
// plus distance driven since the most recent charge (independent of time range).
func (r *Repo) ChargeRangeStats(ctx context.Context, carID int64, from, to time.Time) (*ChargeRangeStats, error) {
	var s ChargeRangeStats

	// Core counts + AC/DC breakdown using TeslaMate's charger_phases heuristic:
	// mode(charger_phases) IS NULL or 0 => DC, otherwise AC.
	err := r.db.QueryRow(ctx, `
		WITH typed AS (
			SELECT
				cp.id,
				cp.charge_energy_added,
				cp.duration_min,
				cp.cost,
				CASE WHEN NULLIF(mode() WITHIN GROUP (ORDER BY ch.charger_phases), 0) IS NULL
					THEN 'DC' ELSE 'AC'
				END AS charge_type
			FROM charging_processes cp
			JOIN charges ch ON ch.charging_process_id = cp.id
			WHERE cp.car_id = $1
				AND cp.start_date >= $2 AND cp.start_date < $3
				AND cp.end_date IS NOT NULL
			GROUP BY cp.id
		)
		SELECT
			COUNT(*),
			COALESCE(SUM(charge_energy_added), 0),
			COALESCE(SUM(cost), 0),
			COALESCE(SUM(CASE WHEN charge_type = 'AC' THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN charge_type = 'AC' THEN charge_energy_added ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN charge_type = 'AC' THEN duration_min ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN charge_type = 'DC' THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN charge_type = 'DC' THEN charge_energy_added ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN charge_type = 'DC' THEN duration_min ELSE 0 END), 0)
		FROM typed`,
		carID, from, to,
	).Scan(
		&s.ChargeCount, &s.TotalEnergyKWh, &s.TotalCost,
		&s.ACCount, &s.ACEnergyKWh, &s.ACDurationMin,
		&s.DCCount, &s.DCEnergyKWh, &s.DCDurationMin,
	)
	if err != nil {
		return nil, err
	}

	return &s, nil
}

// GetSinceLastCharge returns distance and energy consumption since the most recent charge.
// Returns nil if there are no completed charging processes for this car.
// Energy = (last_charge_end_rated_range - current_rated_range) * car.efficiency
func (r *Repo) GetSinceLastCharge(ctx context.Context, carID int64) (*SinceLastCharge, error) {
	// Check if any completed charge exists
	var hasCharge bool
	err := r.db.QueryRow(ctx, `
		SELECT EXISTS(
			SELECT 1 FROM charging_processes
			WHERE car_id = $1 AND end_date IS NOT NULL
		)`, carID,
	).Scan(&hasCharge)
	if err != nil {
		return nil, err
	}
	if !hasCharge {
		return nil, nil
	}

	var s SinceLastCharge

	err = r.db.QueryRow(ctx, `
		WITH last_charge AS (
			SELECT cp.end_rated_range_km, p.odometer
			FROM charging_processes cp
			JOIN positions p ON p.id = cp.position_id
			WHERE cp.car_id = $1 AND cp.end_date IS NOT NULL
			ORDER BY cp.end_date DESC LIMIT 1
		),
		current AS (
			SELECT odometer, rated_battery_range_km
			FROM positions
			WHERE car_id = $1 AND odometer IS NOT NULL
			ORDER BY date DESC LIMIT 1
		)
		SELECT
			COALESCE(cur.odometer - lc.odometer, 0),
			CASE WHEN lc.end_rated_range_km IS NOT NULL AND cur.rated_battery_range_km IS NOT NULL
				THEN (lc.end_rated_range_km - cur.rated_battery_range_km) * c.efficiency
			END
		FROM current cur
		CROSS JOIN last_charge lc
		CROSS JOIN cars c
		WHERE c.id = $1`,
		carID,
	).Scan(&s.KmSinceLastCharge, &s.EnergyUsedSinceLastKWh)
	if err != nil {
		return nil, err
	}

	if s.EnergyUsedSinceLastKWh != nil && s.KmSinceLastCharge > 0 {
		v := *s.EnergyUsedSinceLastKWh / s.KmSinceLastCharge * 1000
		s.ConsumptionSinceLastWhPerKm = &v
	}

	return &s, nil
}

type BatteryHealthSummary struct {
	OriginalCapacityKWh float64              `json:"original_capacity_kwh"`
	CurrentCapacityKWh  float64              `json:"current_capacity_kwh"`
	HealthPct           float64              `json:"health_pct"`
	CapacityLossKWh     float64              `json:"capacity_loss_kwh"`
	OriginalRangeKm     float64              `json:"original_range_km"`
	CurrentRangeKm      float64              `json:"current_range_km"`
	RangeLossKm         float64              `json:"range_loss_km"`
	History             []BatteryHealthPoint `json:"history"`
}

// BatteryHealthSummary computes battery degradation metrics.
// LFP: charge-delta method (100 * energy_added / soc_delta).
// NCM: rated_range method (rated_range * efficiency * 100 / battery_level).
// Original capacity = MAX across all sessions; current = AVG of recent sessions.
func (r *Repo) BatteryHealthSummary(ctx context.Context, carID int64, lfp bool) (*BatteryHealthSummary, error) {
	var s BatteryHealthSummary

	if lfp {
		// LFP: charge-delta using settled SOC from charging_processes.
		err := r.db.QueryRow(ctx, `
			WITH per_session AS (
				SELECT
					100.0 * cp.charge_energy_added
						/ GREATEST(1, cp.end_battery_level - cp.start_battery_level) AS cap_kwh,
					cp.end_date
				FROM charging_processes cp
				JOIN cars ON cars.id = cp.car_id
				WHERE cp.car_id = $1
					AND cp.end_date IS NOT NULL
					AND cp.charge_energy_added >= cars.efficiency
					AND cp.start_battery_level IS NOT NULL
					AND cp.end_battery_level IS NOT NULL
					AND cp.end_battery_level - cp.start_battery_level >= 10
			)
			SELECT
				COALESCE(MAX(cap_kwh), 0),
				COALESCE((
					SELECT AVG(cap_kwh) FROM (
						SELECT cap_kwh FROM per_session ORDER BY end_date DESC LIMIT 10
					) recent
				), 0)
			FROM per_session`,
			carID,
		).Scan(&s.OriginalCapacityKWh, &s.CurrentCapacityKWh)
		if err != nil {
			return nil, err
		}
	} else {
		err := r.db.QueryRow(ctx, `
			WITH eff AS (
				SELECT efficiency FROM cars WHERE id = $1
			),
			per_session AS (
				SELECT
					c.rated_battery_range_km * eff.efficiency * 100 / c.battery_level AS cap_kwh,
					cp.end_date
				FROM charging_processes cp
				JOIN (
					SELECT charging_process_id, MAX(date) AS date
					FROM charges WHERE battery_level > 0
					GROUP BY charging_process_id
				) lc ON cp.id = lc.charging_process_id
				JOIN charges c ON c.charging_process_id = cp.id AND c.date = lc.date
				CROSS JOIN eff
				WHERE cp.car_id = $1
					AND cp.end_date IS NOT NULL
					AND cp.charge_energy_added >= eff.efficiency
			)
			SELECT
				COALESCE(MAX(cap_kwh), 0),
				COALESCE((
					SELECT AVG(cap_kwh) FROM (
						SELECT cap_kwh FROM per_session ORDER BY end_date DESC LIMIT 10
					) recent
				), 0)
			FROM per_session`,
			carID,
		).Scan(&s.OriginalCapacityKWh, &s.CurrentCapacityKWh)
		if err != nil {
			return nil, err
		}
	}

	if s.OriginalCapacityKWh > 0 {
		s.HealthPct = s.CurrentCapacityKWh / s.OriginalCapacityKWh * 100
		s.CapacityLossKWh = s.OriginalCapacityKWh - s.CurrentCapacityKWh
	}

	// Range from charging_processes end values (one per session, less noisy
	// than per-charge records). Max uses high-SOC sessions (>=95%) to avoid
	// extrapolation error; current uses recent 10 sessions.
	var maxRange, curRange float64
	_ = r.db.QueryRow(ctx, `
		SELECT
			COALESCE((
				SELECT MAX(end_rated_range_km * 100.0 / end_battery_level)
				FROM charging_processes
				WHERE car_id = $1
					AND end_date IS NOT NULL
					AND end_battery_level >= 95
					AND end_rated_range_km IS NOT NULL
			), 0),
			COALESCE((SELECT AVG(r100) FROM (
				SELECT end_rated_range_km * 100.0 / end_battery_level AS r100
				FROM charging_processes
				WHERE car_id = $1
					AND end_date IS NOT NULL
					AND end_battery_level > 0
					AND end_rated_range_km IS NOT NULL
				ORDER BY end_date DESC LIMIT 10
			) recent), 0)`,
		carID,
	).Scan(&maxRange, &curRange)
	s.OriginalRangeKm = maxRange
	s.CurrentRangeKm = curRange
	s.RangeLossKm = maxRange - curRange

	history, err := r.BatteryHealth(ctx, carID, lfp)
	if err != nil {
		return nil, err
	}
	s.History = history

	return &s, nil
}
