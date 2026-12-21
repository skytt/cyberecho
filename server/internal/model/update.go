package model

import "time"

type Update struct {
	ID        int64      `json:"id" db:"id"`
	CarID     int64      `json:"car_id" db:"car_id"`
	StartDate time.Time  `json:"start_date" db:"start_date"`
	EndDate   *time.Time `json:"end_date,omitempty" db:"end_date"`
	Version   string     `json:"version" db:"version"`
}
