package collector

import (
	"strings"
	"time"

	"github.com/skytt/cyberecho/server/internal/consts"
	"github.com/skytt/cyberecho/server/internal/convert"
	"github.com/skytt/cyberecho/server/internal/model"
	"github.com/skytt/cyberecho/server/internal/tesla"
)

func ptr[T any](v T) *T { return &v }

// VehicleDataToPosition converts a Tesla API response to a Position record.
func VehicleDataToPosition(carID int64, vd *tesla.VehicleData, driveID *int64) *model.Position {
	return convert.VehicleDataToPositionAt(carID, vd, driveID, time.Now())
}

func VehicleDataToPositionAt(carID int64, vd *tesla.VehicleData, driveID *int64, at time.Time) *model.Position {
	return convert.VehicleDataToPositionAt(carID, vd, driveID, at)
}

func VehicleDataToChargeAt(cpID int64, vd *tesla.VehicleData, at time.Time) *model.Charge {
	return convert.VehicleDataToChargeAt(cpID, vd, at)
}

// StreamDataToPosition converts streaming data to a Position record.
func StreamDataToPosition(carID int64, sd tesla.StreamData, driveID *int64) *model.Position {
	p := &model.Position{
		CarID:   carID,
		DriveID: driveID,
		Date:    sd.Time,
	}
	if sd.EstLat != nil {
		p.Latitude = *sd.EstLat
	}
	if sd.EstLng != nil {
		p.Longitude = *sd.EstLng
	}
	p.Speed = convert.MphToKmh(sd.Speed)
	p.Power = sd.Power
	p.Odometer = convert.MilesToKm(sd.Odometer)
	if sd.SOC != nil {
		p.BatteryLevel = sd.SOC
	}
	p.IdealBatteryRangeKm = convert.MilesToKmFromInt(sd.Range)
	p.EstBatteryRangeKm = convert.MilesToKmFromInt(sd.EstRange)
	return p
}

// IdentifyModel returns model letter and efficiency from car_type string.
func IdentifyModel(carType string) (string, float64) {
	ct := strings.ToLower(carType)
	switch {
	case strings.HasPrefix(ct, "models") || strings.HasPrefix(ct, "lychee"):
		return "S", 0.189
	case strings.HasPrefix(ct, "model3"):
		return "3", 0.153
	case strings.HasPrefix(ct, "modelx") || strings.HasPrefix(ct, "tamarind"):
		return "X", 0.226
	case strings.HasPrefix(ct, "modely"):
		return "Y", 0.153
	default:
		return "?", 0.153
	}
}

// CanFallAsleep checks if the vehicle is eligible to enter suspend mode.
func CanFallAsleep(vd *tesla.VehicleData, reqNotUnlocked bool) bool {
	vs := vd.VehicleState
	cs := vd.ClimateState
	ds := vd.DriveState

	if vs != nil && vs.IsUserPresent != nil && *vs.IsUserPresent {
		return false
	}
	if cs != nil && cs.IsPreconditioning != nil && *cs.IsPreconditioning {
		return false
	}
	if cs != nil && cs.ClimateKeeperMode != nil && *cs.ClimateKeeperMode == consts.ClimateKeeperDog {
		return false
	}
	if vs != nil && vs.SentryMode != nil && *vs.SentryMode {
		return false
	}
	if vs != nil && vs.SoftwareUpdate != nil && vs.SoftwareUpdate.Status == consts.UpdateStatusDownloading {
		return false
	}
	if vs != nil {
		for _, door := range []*int{vs.DF, vs.DR, vs.PF, vs.PR, vs.FT, vs.RT} {
			if door != nil && *door > 0 {
				return false
			}
		}
	}
	if reqNotUnlocked && vs != nil && vs.Locked != nil && !*vs.Locked {
		return false
	}
	if ds != nil && ds.Power != nil && *ds.Power > 0 {
		return false
	}
	return true
}
