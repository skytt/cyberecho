package model

import "time"

type Drive struct {
	ID                int64      `json:"id" db:"id"`
	CarID             int64      `json:"car_id" db:"car_id"`
	StartDate         time.Time  `json:"start_date" db:"start_date"`
	EndDate           *time.Time `json:"end_date,omitempty" db:"end_date"`
	StartPositionID   *int64     `json:"-" db:"start_position_id"`
	EndPositionID     *int64     `json:"-" db:"end_position_id"`
	StartAddressID    *int64     `json:"-" db:"start_address_id"`
	EndAddressID      *int64     `json:"-" db:"end_address_id"`
	StartGeofenceID   *int64     `json:"-" db:"start_geofence_id"`
	EndGeofenceID     *int64     `json:"-" db:"end_geofence_id"`
	Distance          *float64   `json:"distance,omitempty" db:"distance"`
	DurationMin       *int       `json:"duration_min,omitempty" db:"duration_min"`
	SpeedMax          *int       `json:"speed_max,omitempty" db:"speed_max"`
	PowerMax          *int       `json:"power_max,omitempty" db:"power_max"`
	PowerMin          *int       `json:"power_min,omitempty" db:"power_min"`
	OutsideTempAvg    *float64   `json:"outside_temp_avg,omitempty" db:"outside_temp_avg"`
	InsideTempAvg     *float64   `json:"inside_temp_avg,omitempty" db:"inside_temp_avg"`
	StartIdealRangeKm *float64   `json:"start_ideal_range_km,omitempty" db:"start_ideal_range_km"`
	EndIdealRangeKm   *float64   `json:"end_ideal_range_km,omitempty" db:"end_ideal_range_km"`
	StartRatedRangeKm *float64   `json:"start_rated_range_km,omitempty" db:"start_rated_range_km"`
	EndRatedRangeKm   *float64   `json:"end_rated_range_km,omitempty" db:"end_rated_range_km"`
	StartKm           *float64   `json:"start_km,omitempty" db:"start_km"`
	EndKm             *float64   `json:"end_km,omitempty" db:"end_km"`
	Ascent            *int       `json:"ascent,omitempty" db:"ascent"`
	Descent           *int       `json:"descent,omitempty" db:"descent"`

	// Populated by joins, not stored directly
	StartAddress      string   `json:"start_address,omitempty"`
	EndAddress        string   `json:"end_address,omitempty"`
	StartBatteryLevel *int     `json:"start_battery_level,omitempty"`
	EndBatteryLevel   *int     `json:"end_battery_level,omitempty"`
	EnergyUsedKWh     *float64 `json:"energy_used_kwh,omitempty"`
}

type SpeedHistogramBucket struct {
	SpeedKmh   int     `json:"speed_kmh"`
	ElapsedPct float64 `json:"elapsed_pct"`
	TimeSec    float64 `json:"time_sec"`
}
