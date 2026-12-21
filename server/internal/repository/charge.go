package repository

import (
	"context"
	"time"

	"github.com/skytt/cyberecho/server/internal/model"
)

func (r *Repo) StartChargingProcess(ctx context.Context, carID, positionID int64, date time.Time) (int64, error) {
	var id int64
	err := r.db.QueryRow(ctx, `
		WITH existing AS (
			SELECT id
			FROM charging_processes
			WHERE car_id = $1 AND end_date IS NULL
			ORDER BY start_date DESC
			LIMIT 1
		), inserted AS (
			INSERT INTO charging_processes (car_id, position_id, start_date)
			SELECT $1, $2, $3
			WHERE NOT EXISTS (SELECT 1 FROM existing)
			RETURNING id
		)
		SELECT id FROM inserted
		UNION ALL
		SELECT id FROM existing
		LIMIT 1`, carID, positionID, date).Scan(&id)
	return id, err
}

// CompleteChargingProcess aggregates stats from charges and finalizes.
// For wall-side energy (charge_energy_used): prefers telemetry ACChargingEnergyIn
// when available (direct measurement); falls back to TeslaMate's power integration.
func (r *Repo) CompleteChargingProcess(ctx context.Context, cpID int64, costPerKWh *float64) error {
	_, err := r.db.Exec(ctx, `
		WITH phase_stats AS (
			SELECT
				AVG(charger_power * 1000.0
					/ NULLIF(charger_actual_current * charger_voltage, 0)) AS derived,
				AVG(charger_phases)::int AS reported,
				COUNT(*) AS n
			FROM charges
			WHERE charging_process_id = $1 AND charger_power > 0
		),
		corrected_phases AS (
			SELECT CASE
				WHEN n <= 15 OR derived IS NULL OR derived <= 0 THEN NULL
				WHEN reported = round(derived)::int THEN reported::double precision
				WHEN reported = 3 AND abs(derived / sqrt(3.0) - 1) <= 0.1 THEN sqrt(3.0)
				WHEN abs(round(derived) - derived) <= 0.3 THEN round(derived)::double precision
				ELSE NULL
			END AS phases
			FROM phase_stats
		),
		integrated_energy AS (
			SELECT SUM(eu) AS total FROM (
				SELECT
					CASE
						WHEN c.charger_phases IS NULL THEN c.charger_power
						ELSE c.charger_actual_current * c.charger_voltage
						     * COALESCE(cp.phases, c.charger_phases) / 1000.0
					END
					* EXTRACT(EPOCH FROM (c.date - LAG(c.date) OVER (ORDER BY c.date)))
					/ 3600.0 AS eu
				FROM charges c CROSS JOIN corrected_phases cp
				WHERE c.charging_process_id = $1
			) sub WHERE eu >= 0
		),
		telemetry_ac AS (
			SELECT MAX(ac_charging_energy_in) AS wall_energy
			FROM charges
			WHERE charging_process_id = $1
			  AND ac_charging_energy_in IS NOT NULL
			  AND NOT EXISTS (
				SELECT 1 FROM charges
				WHERE charging_process_id = $1 AND fast_charger_present = true
			  )
		),
		energy AS (
			SELECT COALESCE(ta.wall_energy, ie.total) AS total
			FROM integrated_energy ie, telemetry_ac ta
		),
		agg AS (
			SELECT
				MAX(date) AS end_date,
				MIN(date) AS start_date,
				MAX(charge_energy_added) AS energy_added,
				(SELECT battery_level FROM charges WHERE charging_process_id = $1 ORDER BY date ASC LIMIT 1) AS start_level,
				(SELECT battery_level FROM charges WHERE charging_process_id = $1 ORDER BY date DESC LIMIT 1) AS end_level,
				(SELECT ideal_battery_range_km FROM charges WHERE charging_process_id = $1 ORDER BY date ASC LIMIT 1) AS start_ideal,
				(SELECT ideal_battery_range_km FROM charges WHERE charging_process_id = $1 ORDER BY date DESC LIMIT 1) AS end_ideal,
				(SELECT rated_battery_range_km FROM charges WHERE charging_process_id = $1 ORDER BY date ASC LIMIT 1) AS start_rated,
				(SELECT rated_battery_range_km FROM charges WHERE charging_process_id = $1 ORDER BY date DESC LIMIT 1) AS end_rated,
				AVG(outside_temp) AS outside_temp_avg
			FROM charges WHERE charging_process_id = $1
		)
		UPDATE charging_processes SET
			end_date = agg.end_date,
			charge_energy_added = agg.energy_added,
			charge_energy_used = energy.total,
			start_battery_level = agg.start_level,
			end_battery_level = agg.end_level,
			start_ideal_range_km = agg.start_ideal,
			end_ideal_range_km = agg.end_ideal,
			start_rated_range_km = agg.start_rated,
			end_rated_range_km = agg.end_rated,
			duration_min = EXTRACT(EPOCH FROM (agg.end_date - agg.start_date))::int / 60,
			outside_temp_avg = agg.outside_temp_avg,
			cost = CASE WHEN $2::double precision IS NOT NULL AND $2::double precision > 0
			            THEN agg.energy_added * $2::double precision
			            ELSE charging_processes.cost END
		FROM agg, energy
		WHERE charging_processes.id = $1`, cpID, costPerKWh)
	return err
}

func (r *Repo) InsertCharge(ctx context.Context, ch *model.Charge) (int64, error) {
	var id int64
	err := r.db.QueryRow(ctx, `
		INSERT INTO charges (
			charging_process_id, date, battery_level,
			charge_energy_added, charger_power, charger_actual_current,
			charger_phases, charger_pilot_current, charger_voltage,
			conn_charge_cable, fast_charger_present, fast_charger_brand, fast_charger_type,
			ideal_battery_range_km, rated_battery_range_km,
			outside_temp, battery_heater_on, battery_heater, battery_heater_no_power,
			module_temp_max, module_temp_min,
			not_enough_power_to_heat, ac_charging_energy_in
		) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,$22,$23)
		RETURNING id`,
		ch.ChargingProcessID, ch.Date, ch.BatteryLevel,
		ch.ChargeEnergyAdded, ch.ChargerPower, ch.ChargerActualCurrent,
		ch.ChargerPhases, ch.ChargerPilotCurrent, ch.ChargerVoltage,
		ch.ConnChargeCable, ch.FastChargerPresent, ch.FastChargerBrand, ch.FastChargerType,
		ch.IdealBatteryRangeKm, ch.RatedBatteryRangeKm,
		ch.OutsideTemp, ch.BatteryHeaterOn, ch.BatteryHeater, ch.BatteryHeaterNoPower,
		ch.ModuleTempMax, ch.ModuleTempMin,
		ch.NotEnoughPowerToHeat, ch.ACChargingEnergyIn,
	).Scan(&id)
	return id, err
}

func (r *Repo) ListChargingProcesses(ctx context.Context, carID int64, limit, offset int) ([]model.ChargingProcess, int, error) {
	var total int
	err := r.db.QueryRow(ctx, `SELECT COUNT(*) FROM charging_processes WHERE car_id = $1`, carID).Scan(&total)
	if err != nil {
		return nil, 0, err
	}

	rows, err := r.db.Query(ctx, `
		SELECT cp.id, cp.car_id, cp.start_date, cp.end_date,
		       cp.charge_energy_added, cp.charge_energy_used,
		       cp.start_battery_level, cp.end_battery_level,
		       cp.start_ideal_range_km, cp.end_ideal_range_km,
		       cp.start_rated_range_km, cp.end_rated_range_km,
		       cp.duration_min, cp.outside_temp_avg, cp.cost,
		       COALESCE(a.display_name, '') AS address,
		       p.latitude, p.longitude,
		       (SELECT CASE
		            WHEN NULLIF(mode() WITHIN GROUP (ORDER BY charger_phases), 0) IS NULL
		            THEN 'DC' ELSE 'AC'
		        END FROM charges WHERE charging_process_id = cp.id) AS charge_type,
		       cp.charge_energy_added / NULLIF(GREATEST(cp.charge_energy_used, cp.charge_energy_added), 0) AS efficiency
		FROM charging_processes cp
		LEFT JOIN addresses a ON a.id = cp.address_id
		LEFT JOIN positions p ON p.id = cp.position_id
		WHERE cp.car_id = $1
		ORDER BY cp.start_date DESC
		LIMIT $2 OFFSET $3`, carID, limit, offset)
	if err != nil {
		return nil, 0, err
	}
	defer rows.Close()

	var cps []model.ChargingProcess
	for rows.Next() {
		var cp model.ChargingProcess
		if err := rows.Scan(&cp.ID, &cp.CarID, &cp.StartDate, &cp.EndDate,
			&cp.ChargeEnergyAdded, &cp.ChargeEnergyUsed,
			&cp.StartSOC, &cp.EndSOC,
			&cp.StartIdealRangeKm, &cp.EndIdealRangeKm,
			&cp.StartRatedRangeKm, &cp.EndRatedRangeKm,
			&cp.DurationMin, &cp.OutsideTempAvg, &cp.Cost,
			&cp.Address, &cp.Latitude, &cp.Longitude,
			&cp.ChargeType, &cp.Efficiency); err != nil {
			return nil, 0, err
		}
		cps = append(cps, cp)
	}
	return cps, total, rows.Err()
}

func (r *Repo) GetChargingProcess(ctx context.Context, carID, cpID int64) (*model.ChargingProcess, error) {
	var cp model.ChargingProcess
	err := r.db.QueryRow(ctx, `
		SELECT cp.id, cp.car_id, cp.start_date, cp.end_date,
		       cp.charge_energy_added, cp.charge_energy_used,
		       cp.start_battery_level, cp.end_battery_level,
		       cp.start_ideal_range_km, cp.end_ideal_range_km,
		       cp.start_rated_range_km, cp.end_rated_range_km,
		       cp.duration_min, cp.outside_temp_avg, cp.cost,
		       COALESCE(a.display_name, '') AS address,
		       p.latitude, p.longitude,
		       (SELECT CASE
		            WHEN NULLIF(mode() WITHIN GROUP (ORDER BY charger_phases), 0) IS NULL
		            THEN 'DC' ELSE 'AC'
		        END FROM charges WHERE charging_process_id = cp.id) AS charge_type,
		       cp.charge_energy_added / NULLIF(GREATEST(cp.charge_energy_used, cp.charge_energy_added), 0) AS efficiency
		FROM charging_processes cp
		LEFT JOIN addresses a ON a.id = cp.address_id
		LEFT JOIN positions p ON p.id = cp.position_id
		WHERE cp.id = $2 AND cp.car_id = $1`, carID, cpID,
	).Scan(&cp.ID, &cp.CarID, &cp.StartDate, &cp.EndDate,
		&cp.ChargeEnergyAdded, &cp.ChargeEnergyUsed,
		&cp.StartSOC, &cp.EndSOC,
		&cp.StartIdealRangeKm, &cp.EndIdealRangeKm,
		&cp.StartRatedRangeKm, &cp.EndRatedRangeKm,
		&cp.DurationMin, &cp.OutsideTempAvg, &cp.Cost,
		&cp.Address, &cp.Latitude, &cp.Longitude,
		&cp.ChargeType, &cp.Efficiency)
	return &cp, err
}

func (r *Repo) GetCharges(ctx context.Context, cpID int64) ([]model.Charge, error) {
	rows, err := r.db.Query(ctx, `
		SELECT id, charging_process_id, date, battery_level,
		       charge_energy_added, charger_power, charger_actual_current,
		       charger_phases, charger_voltage, charger_pilot_current,
		       conn_charge_cable, fast_charger_present, fast_charger_brand, fast_charger_type,
		       ideal_battery_range_km, rated_battery_range_km,
		       outside_temp, battery_heater_on, ac_charging_energy_in
		FROM charges WHERE charging_process_id = $1
		ORDER BY date ASC`, cpID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var charges []model.Charge
	for rows.Next() {
		var ch model.Charge
		if err := rows.Scan(&ch.ID, &ch.ChargingProcessID, &ch.Date,
			&ch.BatteryLevel,
			&ch.ChargeEnergyAdded, &ch.ChargerPower, &ch.ChargerActualCurrent,
			&ch.ChargerPhases, &ch.ChargerVoltage, &ch.ChargerPilotCurrent,
			&ch.ConnChargeCable, &ch.FastChargerPresent, &ch.FastChargerBrand, &ch.FastChargerType,
			&ch.IdealBatteryRangeKm, &ch.RatedBatteryRangeKm,
			&ch.OutsideTemp, &ch.BatteryHeaterOn, &ch.ACChargingEnergyIn); err != nil {
			return nil, err
		}
		charges = append(charges, ch)
	}
	return charges, rows.Err()
}

// GetLatestChargeForCar returns the most recent charge record for an active
// (unclosed) charging process belonging to the given car.
func (r *Repo) GetLatestChargeForCar(ctx context.Context, carID int64) (*model.Charge, error) {
	var ch model.Charge
	err := r.db.QueryRow(ctx, `
		SELECT c.id, c.charging_process_id, c.date,
		       c.battery_level,
		       c.charge_energy_added, c.charger_power,
		       c.charger_actual_current, c.charger_phases, c.charger_voltage,
		       c.ideal_battery_range_km, c.rated_battery_range_km,
		       c.outside_temp
		FROM charges c
		JOIN charging_processes cp ON cp.id = c.charging_process_id
		WHERE cp.car_id = $1 AND cp.end_date IS NULL
		ORDER BY c.date DESC LIMIT 1`, carID,
	).Scan(&ch.ID, &ch.ChargingProcessID, &ch.Date,
		&ch.BatteryLevel,
		&ch.ChargeEnergyAdded, &ch.ChargerPower,
		&ch.ChargerActualCurrent, &ch.ChargerPhases, &ch.ChargerVoltage,
		&ch.IdealBatteryRangeKm, &ch.RatedBatteryRangeKm,
		&ch.OutsideTemp)
	if err != nil {
		return nil, err
	}
	return &ch, nil
}

func (r *Repo) UpdateChargeCost(ctx context.Context, carID, cpID int64, cost float64) error {
	tag, err := r.db.Exec(ctx, `UPDATE charging_processes SET cost = $3 WHERE id = $2 AND car_id = $1`, carID, cpID, cost)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}
