package model

import "time"

type ChargingProcess struct {
	ID                int64      `json:"id" db:"id"`
	CarID             int64      `json:"car_id" db:"car_id"`
	PositionID        *int64     `json:"-" db:"position_id"`
	AddressID         *int64     `json:"-" db:"address_id"`
	GeofenceID        *int64     `json:"-" db:"geofence_id"`
	StartDate         time.Time  `json:"start_date" db:"start_date"`
	EndDate           *time.Time `json:"end_date,omitempty" db:"end_date"`
	ChargeEnergyAdded *float64   `json:"charge_energy_added,omitempty" db:"charge_energy_added"`
	ChargeEnergyUsed  *float64   `json:"charge_energy_used,omitempty" db:"charge_energy_used"`
	StartSOC          *int       `json:"start_soc,omitempty" db:"start_battery_level"`
	EndSOC            *int       `json:"end_soc,omitempty" db:"end_battery_level"`
	StartIdealRangeKm *float64   `json:"start_ideal_range_km,omitempty" db:"start_ideal_range_km"`
	EndIdealRangeKm   *float64   `json:"end_ideal_range_km,omitempty" db:"end_ideal_range_km"`
	StartRatedRangeKm *float64   `json:"start_rated_range_km,omitempty" db:"start_rated_range_km"`
	EndRatedRangeKm   *float64   `json:"end_rated_range_km,omitempty" db:"end_rated_range_km"`
	DurationMin       *int       `json:"duration_min,omitempty" db:"duration_min"`
	OutsideTempAvg    *float64   `json:"outside_temp_avg,omitempty" db:"outside_temp_avg"`
	Cost              *float64   `json:"cost,omitempty" db:"cost"`

	// Populated by joins / computed
	Address    string   `json:"address,omitempty"`
	Latitude   *float64 `json:"latitude,omitempty"`
	Longitude  *float64 `json:"longitude,omitempty"`
	ChargeType string   `json:"charge_type"`
	Efficiency *float64 `json:"efficiency,omitempty"`
}

type Charge struct {
	ID                   int64     `json:"id" db:"id"`
	ChargingProcessID    int64     `json:"charging_process_id" db:"charging_process_id"`
	Date                 time.Time `json:"date" db:"date"`
	BatteryLevel         *int      `json:"battery_level,omitempty" db:"battery_level"`
	ChargeEnergyAdded    *float64  `json:"charge_energy_added,omitempty" db:"charge_energy_added"`
	ChargerPower         *int      `json:"charger_power,omitempty" db:"charger_power"`
	ChargerActualCurrent *int      `json:"charger_actual_current,omitempty" db:"charger_actual_current"`
	ChargerPhases        *int      `json:"charger_phases,omitempty" db:"charger_phases"`
	ChargerVoltage       *int      `json:"charger_voltage,omitempty" db:"charger_voltage"`
	ChargerPilotCurrent  *int      `json:"charger_pilot_current,omitempty" db:"charger_pilot_current"`
	ConnChargeCable      *string   `json:"conn_charge_cable,omitempty" db:"conn_charge_cable"`
	FastChargerPresent   *bool     `json:"fast_charger_present,omitempty" db:"fast_charger_present"`
	FastChargerBrand     *string   `json:"fast_charger_brand,omitempty" db:"fast_charger_brand"`
	FastChargerType      *string   `json:"fast_charger_type,omitempty" db:"fast_charger_type"`
	IdealBatteryRangeKm  *float64  `json:"ideal_battery_range_km,omitempty" db:"ideal_battery_range_km"`
	RatedBatteryRangeKm  *float64  `json:"rated_battery_range_km,omitempty" db:"rated_battery_range_km"`
	OutsideTemp          *float64  `json:"outside_temp,omitempty" db:"outside_temp"`
	BatteryHeaterOn      *bool     `json:"battery_heater_on,omitempty" db:"battery_heater_on"`
	BatteryHeater        *bool     `json:"battery_heater,omitempty" db:"battery_heater"`
	BatteryHeaterNoPower *bool     `json:"battery_heater_no_power,omitempty" db:"battery_heater_no_power"`
	ModuleTempMax        *float64  `json:"module_temp_max,omitempty" db:"module_temp_max"`
	ModuleTempMin        *float64  `json:"module_temp_min,omitempty" db:"module_temp_min"`
	NotEnoughPowerToHeat *bool     `json:"not_enough_power_to_heat,omitempty" db:"not_enough_power_to_heat"`
	ACChargingEnergyIn   *float64  `json:"-" db:"ac_charging_energy_in"`
}
