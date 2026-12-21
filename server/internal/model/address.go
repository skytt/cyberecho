package model

type Address struct {
	ID            int64   `json:"id" db:"id"`
	DisplayName   *string `json:"display_name,omitempty" db:"display_name"`
	Latitude      float64 `json:"latitude" db:"latitude"`
	Longitude     float64 `json:"longitude" db:"longitude"`
	Name          *string `json:"name,omitempty" db:"name"`
	HouseNumber   *string `json:"house_number,omitempty" db:"house_number"`
	Road          *string `json:"road,omitempty" db:"road"`
	Neighbourhood *string `json:"neighbourhood,omitempty" db:"neighbourhood"`
	City          *string `json:"city,omitempty" db:"city"`
	County        *string `json:"county,omitempty" db:"county"`
	Postcode      *string `json:"postcode,omitempty" db:"postcode"`
	State         *string `json:"state,omitempty" db:"state"`
	StateDistrict *string `json:"state_district,omitempty" db:"state_district"`
	Country       *string `json:"country,omitempty" db:"country"`
	GeofenceID    *int64  `json:"geofence_id,omitempty" db:"geofence_id"`
}
