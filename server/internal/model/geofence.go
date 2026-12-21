package model

type Geofence struct {
	ID          int64    `json:"id" db:"id"`
	Name        string   `json:"name" db:"name"`
	Latitude    float64  `json:"latitude" db:"latitude"`
	Longitude   float64  `json:"longitude" db:"longitude"`
	Radius      int      `json:"radius" db:"radius"`
	BillingType *string  `json:"billing_type,omitempty" db:"billing_type"`
	CostPerUnit *float64 `json:"cost_per_unit,omitempty" db:"cost_per_unit"`
	SessionFee  *float64 `json:"session_fee,omitempty" db:"session_fee"`
}
