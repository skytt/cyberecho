package convert

import (
	"math"
	"strings"
	"time"

	"github.com/skytt/cyberecho/server/internal/model"
	"github.com/skytt/cyberecho/server/internal/tesla"
)

const (
	miToKm               = 1.60934
	teslaInvalidSentinel = "<invalid>"
)

// VehicleDataToPositionAt converts a Tesla API VehicleData to a Position record at a given time.
func VehicleDataToPositionAt(carID int64, vd *tesla.VehicleData, driveID *int64, at time.Time) *model.Position {
	p := &model.Position{
		CarID:   carID,
		DriveID: driveID,
		Date:    at,
	}

	if ds := vd.DriveState; ds != nil {
		if ds.Latitude != nil {
			p.Latitude = *ds.Latitude
		}
		if ds.Longitude != nil {
			p.Longitude = *ds.Longitude
		}
		p.Speed = mphToKmh(ds.Speed)
		p.Power = ds.Power
	}

	if vs := vd.VehicleState; vs != nil {
		p.Odometer = milesToKm(vs.Odometer)
		p.TpmsPressureFL = roundPtr(vs.TpmsPressureFL, 2)
		p.TpmsPressureFR = roundPtr(vs.TpmsPressureFR, 2)
		p.TpmsPressureRL = roundPtr(vs.TpmsPressureRL, 2)
		p.TpmsPressureRR = roundPtr(vs.TpmsPressureRR, 2)
	}

	if cs := vd.ChargeState; cs != nil {
		p.BatteryLevel = cs.BatteryLevel
		p.IdealBatteryRangeKm = milesToKm(cs.IdealBatteryRange)
		p.EstBatteryRangeKm = milesToKm(cs.EstBatteryRange)
		p.RatedBatteryRangeKm = milesToKm(cs.BatteryRange)
		p.BatteryHeaterOn = cs.BatteryHeaterOn
	}

	if cl := vd.ClimateState; cl != nil {
		p.OutsideTemp = roundPtr(cl.OutsideTemp, 1)
		p.InsideTemp = roundPtr(cl.InsideTemp, 1)
		p.IsClimateOn = cl.IsClimateOn
		p.IsFrontDefrosterOn = cl.IsFrontDefrosterOn
		p.IsRearDefrosterOn = cl.IsRearDefrosterOn
		p.FanStatus = cl.FanStatus
		p.DriverTempSetting = roundPtr(cl.DriverTempSetting, 1)
		p.PassengerTempSetting = roundPtr(cl.PassengerTempSetting, 1)
		p.BatteryHeater = cl.BatteryHeater
		p.BatteryHeaterNoPower = cl.BatteryHeaterNoPower
		p.ModuleTempMax = roundPtr(cl.ModuleTempMax, 1)
		p.ModuleTempMin = roundPtr(cl.ModuleTempMin, 1)
	}

	return p
}

// VehicleDataToChargeAt converts a Tesla API VehicleData to a Charge record at a given time.
func VehicleDataToChargeAt(cpID int64, vd *tesla.VehicleData, at time.Time) *model.Charge {
	cs := vd.ChargeState
	if cs == nil {
		return nil
	}
	ch := &model.Charge{
		ChargingProcessID:    cpID,
		Date:                 at,
		BatteryLevel:         cs.BatteryLevel,
		ChargeEnergyAdded:    cs.ChargeEnergyAdded,
		ChargerPower:         cs.ChargerPower,
		ChargerActualCurrent: cs.ChargerActualCurrent,
		ChargerPhases:        cs.ChargerPhases,
		ChargerVoltage:       cs.ChargerVoltage,
		ChargerPilotCurrent:  cs.ChargerPilotCurrent,
		ConnChargeCable:      cs.ConnChargeCable,
		FastChargerPresent:   cs.FastChargerPresent,
		FastChargerBrand:     CleanInvalidStr(cs.FastChargerBrand),
		FastChargerType:      CleanInvalidStr(cs.FastChargerType),
		IdealBatteryRangeKm:  milesToKm(cs.IdealBatteryRange),
		RatedBatteryRangeKm:  milesToKm(cs.BatteryRange),
		BatteryHeaterOn:      cs.BatteryHeaterOn,
		NotEnoughPowerToHeat: cs.NotEnoughPowerToHeat,
	}
	if cs.ChargeEnergyUsedAC != nil {
		ch.ACChargingEnergyIn = cs.ChargeEnergyUsedAC
	}
	if vd.ClimateState != nil {
		ch.OutsideTemp = roundPtr(vd.ClimateState.OutsideTemp, 1)
		ch.BatteryHeater = vd.ClimateState.BatteryHeater
		ch.BatteryHeaterNoPower = vd.ClimateState.BatteryHeaterNoPower
		ch.ModuleTempMax = roundPtr(vd.ClimateState.ModuleTempMax, 1)
		ch.ModuleTempMin = roundPtr(vd.ClimateState.ModuleTempMin, 1)
	}
	return ch
}

func MilesToKm(mi *float64) *float64 {
	return milesToKm(mi)
}

func MilesToKmFromInt(mi *int) *float64 {
	return milesToKmFromInt(mi)
}

func MphToKmh(mph *int) *int {
	return mphToKmh(mph)
}

// CleanInvalidStr converts Tesla's "<invalid>" sentinel to nil.
func CleanInvalidStr(s *string) *string {
	if s == nil || *s == "" || strings.EqualFold(*s, teslaInvalidSentinel) {
		return nil
	}
	return s
}

func roundPtr(v *float64, decimals int) *float64 {
	if v == nil {
		return nil
	}
	shift := math.Pow(10, float64(decimals))
	r := math.Round(*v*shift) / shift
	return &r
}

func milesToKm(mi *float64) *float64 {
	if mi == nil {
		return nil
	}
	km := *mi * miToKm
	return &km
}

func milesToKmFromInt(mi *int) *float64 {
	if mi == nil {
		return nil
	}
	km := float64(*mi) * miToKm
	return &km
}

func mphToKmh(mph *int) *int {
	if mph == nil {
		return nil
	}
	kmh := int(float64(*mph) * miToKm)
	return &kmh
}
