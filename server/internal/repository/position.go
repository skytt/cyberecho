package repository

import (
	"context"
	"fmt"
	"time"

	"github.com/skytt/cyberecho/server/internal/model"
)

func (r *Repo) InsertPosition(ctx context.Context, p *model.Position) (int64, error) {
	var id int64
	err := r.db.QueryRow(ctx, `
		INSERT INTO positions (
			car_id, drive_id, date, latitude, longitude,
			speed, power, odometer,
			ideal_battery_range_km, est_battery_range_km, rated_battery_range_km,
			battery_level,
			outside_temp, inside_temp,
			is_front_defroster_on, is_rear_defroster_on, is_climate_on,
			fan_status, driver_temp_setting, passenger_temp_setting,
			battery_heater, battery_heater_on, battery_heater_no_power,
			module_temp_max, module_temp_min,
			tpms_pressure_fl, tpms_pressure_fr, tpms_pressure_rl, tpms_pressure_rr
		) VALUES (
			$1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,$22,$23,$24,$25,$26,$27,$28,$29
		) RETURNING id`,
		p.CarID, p.DriveID, p.Date, p.Latitude, p.Longitude,
		p.Speed, p.Power, p.Odometer,
		p.IdealBatteryRangeKm, p.EstBatteryRangeKm, p.RatedBatteryRangeKm,
		p.BatteryLevel,
		p.OutsideTemp, p.InsideTemp,
		p.IsFrontDefrosterOn, p.IsRearDefrosterOn, p.IsClimateOn,
		p.FanStatus, p.DriverTempSetting, p.PassengerTempSetting,
		p.BatteryHeater, p.BatteryHeaterOn, p.BatteryHeaterNoPower,
		p.ModuleTempMax, p.ModuleTempMin,
		p.TpmsPressureFL, p.TpmsPressureFR, p.TpmsPressureRL, p.TpmsPressureRR,
	).Scan(&id)
	return id, err
}

// BatterySnapshot holds the most recent battery/range/charging info from
// either the positions or charges table (whichever is newer).
type BatterySnapshot struct {
	Date              time.Time
	BatteryLevel      *int
	IdealRangeKm      *float64
	RatedRangeKm      *float64
	EstRangeKm        *float64
	OutsideTemp       *float64
	ChargeEnergyAdded *float64
	ChargerPower      *int
	ChargerVoltage    *int
	ChargerCurrent    *int
	ChargerPhases     *int
}

// GetLatestBatterySnapshot returns the freshest battery data by taking the
// newer row from positions UNION charges (the TeslaMate Overview pattern).
func (r *Repo) GetLatestBatterySnapshot(ctx context.Context, carID int64) (*BatterySnapshot, error) {
	var s BatterySnapshot
	err := r.db.QueryRow(ctx, `
		SELECT battery_level,
		       ideal_battery_range_km, rated_battery_range_km, est_battery_range_km,
		       outside_temp, date,
		       charge_energy_added, charger_power, charger_voltage,
		       charger_actual_current, charger_phases
		FROM (
			(SELECT battery_level,
			        ideal_battery_range_km, rated_battery_range_km, est_battery_range_km,
			        outside_temp, date,
			        NULL::double precision AS charge_energy_added,
			        NULL::integer AS charger_power,
			        NULL::integer AS charger_voltage,
			        NULL::integer AS charger_actual_current,
			        NULL::integer AS charger_phases
			 FROM positions
			 WHERE car_id = $1 AND ideal_battery_range_km IS NOT NULL
			 ORDER BY date DESC LIMIT 1)
			UNION ALL
			(SELECT c.battery_level,
			        c.ideal_battery_range_km, c.rated_battery_range_km, NULL,
			        c.outside_temp, c.date,
			        c.charge_energy_added, c.charger_power, c.charger_voltage,
			        c.charger_actual_current, c.charger_phases
			 FROM charges c
			 JOIN charging_processes cp ON cp.id = c.charging_process_id
			 WHERE cp.car_id = $1
			 ORDER BY c.date DESC LIMIT 1)
		) combined
		ORDER BY date DESC LIMIT 1`, carID,
	).Scan(&s.BatteryLevel,
		&s.IdealRangeKm, &s.RatedRangeKm, &s.EstRangeKm,
		&s.OutsideTemp, &s.Date,
		&s.ChargeEnergyAdded, &s.ChargerPower, &s.ChargerVoltage,
		&s.ChargerCurrent, &s.ChargerPhases)
	if err != nil {
		return nil, err
	}
	return &s, nil
}

func (r *Repo) GetLatestPosition(ctx context.Context, carID int64) (*model.Position, error) {
	var p model.Position
	err := r.db.QueryRow(ctx, `
		SELECT id, car_id, drive_id, date, latitude, longitude,
		       speed, power, odometer,
		       ideal_battery_range_km, est_battery_range_km, rated_battery_range_km,
		       battery_level,
		       outside_temp, inside_temp,
		       tpms_pressure_fl, tpms_pressure_fr, tpms_pressure_rl, tpms_pressure_rr
		FROM positions WHERE car_id = $1
		ORDER BY date DESC LIMIT 1`, carID,
	).Scan(&p.ID, &p.CarID, &p.DriveID, &p.Date, &p.Latitude, &p.Longitude,
		&p.Speed, &p.Power, &p.Odometer,
		&p.IdealBatteryRangeKm, &p.EstBatteryRangeKm, &p.RatedBatteryRangeKm,
		&p.BatteryLevel,
		&p.OutsideTemp, &p.InsideTemp,
		&p.TpmsPressureFL, &p.TpmsPressureFR, &p.TpmsPressureRL, &p.TpmsPressureRR)
	return &p, err
}

// GetDrivePositions returns all positions for a drive.
// If bucketMs > 0, positions are downsampled by keeping one per time bucket.
func (r *Repo) GetDrivePositions(ctx context.Context, driveID int64, bucketMs int) ([]model.Position, error) {
	const cols = `id, car_id, drive_id, date, latitude, longitude,
		       speed, power, odometer, battery_level,
		       ideal_battery_range_km, rated_battery_range_km, est_battery_range_km,
		       outside_temp, inside_temp, battery_heater_on,
		       tpms_pressure_fl, tpms_pressure_fr, tpms_pressure_rl, tpms_pressure_rr,
		       module_temp_max, module_temp_min`

	var query string
	if bucketMs > 0 {
		query = fmt.Sprintf(`
			SELECT DISTINCT ON (floor(extract(epoch FROM date) * %d))
			       %s
			FROM positions WHERE drive_id = $1
			ORDER BY floor(extract(epoch FROM date) * %d) ASC, date ASC`,
			1000/bucketMs, cols, 1000/bucketMs)
	} else {
		query = `SELECT ` + cols + ` FROM positions WHERE drive_id = $1 ORDER BY date ASC`
	}

	rows, err := r.db.Query(ctx, query, driveID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var positions []model.Position
	for rows.Next() {
		var p model.Position
		if err := rows.Scan(&p.ID, &p.CarID, &p.DriveID, &p.Date, &p.Latitude, &p.Longitude,
			&p.Speed, &p.Power, &p.Odometer, &p.BatteryLevel,
			&p.IdealBatteryRangeKm, &p.RatedBatteryRangeKm, &p.EstBatteryRangeKm,
			&p.OutsideTemp, &p.InsideTemp, &p.BatteryHeaterOn,
			&p.TpmsPressureFL, &p.TpmsPressureFR, &p.TpmsPressureRL, &p.TpmsPressureRR,
			&p.ModuleTempMax, &p.ModuleTempMin); err != nil {
			return nil, err
		}
		positions = append(positions, p)
	}
	return positions, rows.Err()
}
