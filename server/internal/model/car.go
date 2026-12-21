package model

import "time"

// IsLfpBattery returns true when the car almost certainly has an LFP
// (lithium iron phosphate) battery pack, inferred from VIN encoding.
//
// Priority: VIN digit 7 == 'F' (explicit LFP code) is authoritative.
// Fallback: single-motor Model 3/Y from Shanghai (all LFP since mid-2021)
// or Austin (LFP since MY2022, year code >= 'N').
//
// Note: Tesla VIN digit 7 coding is inconsistent post-2022 — some LFP
// cars still carry 'E' (generic Electric), hence the factory+motor heuristic.
func (c *Car) IsLfpBattery() bool {
	if len(c.VIN) < 11 {
		return false
	}
	if c.VIN[6] == 'F' {
		return true
	}
	if (c.Model != "3" && c.Model != "Y") || !isVINSingleMotor(c.VIN[7]) {
		return false
	}
	switch c.VIN[10] {
	case 'C': // Shanghai
		return true
	case 'A': // Austin, LFP from MY2022 onwards
		return c.VIN[9] >= 'N'
	}
	return false
}

func isVINSingleMotor(ch byte) bool {
	return ch == 'A' || ch == 'D' || ch == 'J'
}

type Car struct {
	ID            int64   `json:"id" db:"id"`
	EID           int64   `json:"eid" db:"eid"`
	VID           int64   `json:"vid" db:"vid"`
	VIN           string  `json:"vin" db:"vin"`
	Name          string  `json:"name" db:"name"`
	Model         string  `json:"model" db:"model"`
	TrimBadging   string  `json:"trim_badging" db:"trim_badging"`
	MarketingName string  `json:"marketing_name" db:"marketing_name"`
	ExteriorColor string  `json:"exterior_color" db:"exterior_color"`
	WheelType     string  `json:"wheel_type" db:"wheel_type"`
	SpoilerType   string  `json:"spoiler_type" db:"spoiler_type"`
	Efficiency    float64 `json:"efficiency" db:"efficiency"`
	APIType       string  `json:"api_type" db:"api_type"` // "owner" or "fleet"
	SettingsID    *int64  `json:"-" db:"settings_id"`
}

type CarSettings struct {
	ID                  int64 `json:"id" db:"id"`
	SuspendMin          int   `json:"suspend_min" db:"suspend_min"`
	SuspendAfterIdleMin int   `json:"suspend_after_idle_min" db:"suspend_after_idle_min"`
	ReqNotUnlocked      bool  `json:"req_not_unlocked" db:"req_not_unlocked"`
	FreeSupercharging   bool  `json:"free_supercharging" db:"free_supercharging"`
	UseStreamingAPI     bool  `json:"use_streaming_api" db:"use_streaming_api"`
	UseFleetTelemetry   bool  `json:"use_fleet_telemetry" db:"use_fleet_telemetry"`
	Enabled           bool     `json:"enabled" db:"enabled"`
	DefaultCostPerKWh *float64 `json:"default_cost_per_kwh,omitempty" db:"default_cost_per_kwh"`
}

type State struct {
	ID        int64      `json:"id" db:"id"`
	CarID     int64      `json:"car_id" db:"car_id"`
	State     string     `json:"state" db:"state"` // online, offline, asleep
	StartDate time.Time  `json:"start_date" db:"start_date"`
	EndDate   *time.Time `json:"end_date,omitempty" db:"end_date"`
}
