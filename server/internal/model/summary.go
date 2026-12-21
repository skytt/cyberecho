package model

import "time"

type SummaryCharging struct {
	ChargerPower      *int     `json:"charger_power,omitempty"`
	ChargerVoltage    *int     `json:"charger_voltage,omitempty"`
	ChargerCurrent    *int     `json:"charger_current,omitempty"`
	ChargerPhases     *int     `json:"charger_phases,omitempty"`
	ChargeEnergyAdded *float64 `json:"charge_energy_added,omitempty"`
}

type SummaryDriving struct {
	Speed *int `json:"speed,omitempty"`
	Power *int `json:"power,omitempty"`
}

// Summary is the snapshot of a vehicle returned by the summary API.
type Summary struct {
	VIN           string  `json:"vin"`
	Name          string  `json:"name"`
	Model         string  `json:"model"`
	TrimBadging   string  `json:"trim_badging"`
	MarketingName string  `json:"marketing_name"`
	ExteriorColor string  `json:"exterior_color"`
	WheelType     string  `json:"wheel_type"`
	SpoilerType   string  `json:"spoiler_type"`
	Efficiency    float64 `json:"efficiency"`

	State string     `json:"state"`
	Since *time.Time `json:"since,omitempty"`

	Latitude  *float64 `json:"latitude,omitempty"`
	Longitude *float64 `json:"longitude,omitempty"`

	BatteryLevel *int     `json:"battery_level,omitempty"`
	IdealRangeKm *float64 `json:"ideal_range_km,omitempty"`
	EstRangeKm         *float64 `json:"est_range_km,omitempty"`
	RatedRangeKm       *float64 `json:"rated_range_km,omitempty"`

	Charging *SummaryCharging `json:"charging,omitempty"`
	Driving  *SummaryDriving  `json:"driving,omitempty"`

	OutsideTemp *float64 `json:"outside_temp,omitempty"`
	InsideTemp  *float64 `json:"inside_temp,omitempty"`

	Odometer *float64 `json:"odometer,omitempty"`

	Version *string `json:"version,omitempty"`

	TpmsPressureFL *float64 `json:"tpms_pressure_fl,omitempty"`
	TpmsPressureFR *float64 `json:"tpms_pressure_fr,omitempty"`
	TpmsPressureRL *float64 `json:"tpms_pressure_rl,omitempty"`
	TpmsPressureRR *float64 `json:"tpms_pressure_rr,omitempty"`

	// Since last charge
	KmSinceLastCharge           *float64 `json:"km_since_last_charge,omitempty"`
	ConsumptionSinceLastWhPerKm *float64 `json:"consumption_since_last_wh_per_km,omitempty"`
}
