package model

import "time"

type Position struct {
	ID                   int64     `json:"id" db:"id"`
	CarID                int64     `json:"car_id" db:"car_id"`
	DriveID              *int64    `json:"drive_id,omitempty" db:"drive_id"`
	Date                 time.Time `json:"date" db:"date"`
	Latitude             float64   `json:"latitude" db:"latitude"`
	Longitude            float64   `json:"longitude" db:"longitude"`
	Speed                *int      `json:"speed,omitempty" db:"speed"`
	Power                *int      `json:"power,omitempty" db:"power"`
	Odometer             *float64  `json:"odometer,omitempty" db:"odometer"`
	IdealBatteryRangeKm  *float64  `json:"ideal_battery_range_km,omitempty" db:"ideal_battery_range_km"`
	EstBatteryRangeKm    *float64  `json:"est_battery_range_km,omitempty" db:"est_battery_range_km"`
	RatedBatteryRangeKm  *float64  `json:"rated_battery_range_km,omitempty" db:"rated_battery_range_km"`
	BatteryLevel         *int      `json:"battery_level,omitempty" db:"battery_level"`
	OutsideTemp          *float64  `json:"outside_temp,omitempty" db:"outside_temp"`
	InsideTemp           *float64  `json:"inside_temp,omitempty" db:"inside_temp"`
	IsFrontDefrosterOn   *bool     `json:"is_front_defroster_on,omitempty" db:"is_front_defroster_on"`
	IsRearDefrosterOn    *bool     `json:"is_rear_defroster_on,omitempty" db:"is_rear_defroster_on"`
	IsClimateOn          *bool     `json:"is_climate_on,omitempty" db:"is_climate_on"`
	FanStatus            *int      `json:"fan_status,omitempty" db:"fan_status"`
	DriverTempSetting    *float64  `json:"driver_temp_setting,omitempty" db:"driver_temp_setting"`
	PassengerTempSetting *float64  `json:"passenger_temp_setting,omitempty" db:"passenger_temp_setting"`
	BatteryHeater        *bool     `json:"battery_heater,omitempty" db:"battery_heater"`
	BatteryHeaterOn      *bool     `json:"battery_heater_on,omitempty" db:"battery_heater_on"`
	BatteryHeaterNoPower *bool     `json:"battery_heater_no_power,omitempty" db:"battery_heater_no_power"`
	ModuleTempMax        *float64  `json:"module_temp_max,omitempty" db:"module_temp_max"`
	ModuleTempMin        *float64  `json:"module_temp_min,omitempty" db:"module_temp_min"`
	TpmsPressureFL       *float64  `json:"tpms_pressure_fl,omitempty" db:"tpms_pressure_fl"`
	TpmsPressureFR       *float64  `json:"tpms_pressure_fr,omitempty" db:"tpms_pressure_fr"`
	TpmsPressureRL       *float64  `json:"tpms_pressure_rl,omitempty" db:"tpms_pressure_rl"`
	TpmsPressureRR       *float64  `json:"tpms_pressure_rr,omitempty" db:"tpms_pressure_rr"`
}
