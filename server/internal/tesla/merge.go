package tesla

// MergeVehicleData merges non-nil fields from src into dst. This is used by
// telemetry accumulators to build a full snapshot from partial events.
func MergeVehicleData(dst, src *VehicleData) {
	if src == nil {
		return
	}
	if src.DriveState != nil {
		if dst.DriveState == nil {
			dst.DriveState = &DriveState{}
		}
		mergeDriveState(dst.DriveState, src.DriveState)
	}
	if src.ChargeState != nil {
		if dst.ChargeState == nil {
			dst.ChargeState = &ChargeState{}
		}
		mergeChargeState(dst.ChargeState, src.ChargeState)
	}
	if src.ClimateState != nil {
		if dst.ClimateState == nil {
			dst.ClimateState = &ClimateState{}
		}
		mergeClimateState(dst.ClimateState, src.ClimateState)
	}
	if src.VehicleState != nil {
		if dst.VehicleState == nil {
			dst.VehicleState = &VehicleState{}
		}
		mergeVehicleState(dst.VehicleState, src.VehicleState)
	}
	if src.State != "" {
		dst.State = src.State
	}
}

// CloneVehicleData returns a deep copy of vd so that callers can safely
// read/modify the returned value without affecting the original. All leaf
// pointer fields are independently allocated.
func CloneVehicleData(vd *VehicleData) *VehicleData {
	if vd == nil {
		return nil
	}
	c := *vd
	if vd.DriveState != nil {
		c.DriveState = cloneDriveState(vd.DriveState)
	}
	if vd.ChargeState != nil {
		c.ChargeState = cloneChargeState(vd.ChargeState)
	}
	if vd.ClimateState != nil {
		c.ClimateState = cloneClimateState(vd.ClimateState)
	}
	if vd.VehicleState != nil {
		c.VehicleState = cloneVehicleState(vd.VehicleState)
	}
	return &c
}

func cloneDriveState(src *DriveState) *DriveState {
	dst := &DriveState{}
	copyPtr(&dst.Latitude, src.Latitude)
	copyPtr(&dst.Longitude, src.Longitude)
	copyPtr(&dst.Speed, src.Speed)
	copyPtr(&dst.Power, src.Power)
	copyPtr(&dst.Heading, src.Heading)
	copyPtr(&dst.ShiftState, src.ShiftState)
	copyPtr(&dst.GpsAsOf, src.GpsAsOf)
	copyPtr(&dst.DebugRawGear, src.DebugRawGear)
	dst.Timestamp = src.Timestamp
	return dst
}

func cloneChargeState(src *ChargeState) *ChargeState {
	dst := &ChargeState{}
	copyPtr(&dst.BatteryLevel, src.BatteryLevel)
	copyPtr(&dst.BatteryRange, src.BatteryRange)
	copyPtr(&dst.EstBatteryRange, src.EstBatteryRange)
	copyPtr(&dst.IdealBatteryRange, src.IdealBatteryRange)
	copyPtr(&dst.ChargingState, src.ChargingState)
	copyPtr(&dst.ChargeLimitSOC, src.ChargeLimitSOC)
	copyPtr(&dst.ChargerPower, src.ChargerPower)
	copyPtr(&dst.ChargerVoltage, src.ChargerVoltage)
	copyPtr(&dst.ChargerActualCurrent, src.ChargerActualCurrent)
	copyPtr(&dst.ChargerPilotCurrent, src.ChargerPilotCurrent)
	copyPtr(&dst.ChargerPhases, src.ChargerPhases)
	copyPtr(&dst.ChargeRate, src.ChargeRate)
	copyPtr(&dst.ChargeEnergyAdded, src.ChargeEnergyAdded)
	copyPtr(&dst.ChargeEnergyUsedAC, src.ChargeEnergyUsedAC)
	copyPtr(&dst.ChargePortDoorOpen, src.ChargePortDoorOpen)
	copyPtr(&dst.TimeToFullCharge, src.TimeToFullCharge)
	copyPtr(&dst.BatteryHeaterOn, src.BatteryHeaterOn)
	copyPtr(&dst.NotEnoughPowerToHeat, src.NotEnoughPowerToHeat)
	copyPtr(&dst.FastChargerPresent, src.FastChargerPresent)
	copyPtr(&dst.FastChargerType, src.FastChargerType)
	copyPtr(&dst.FastChargerBrand, src.FastChargerBrand)
	copyPtr(&dst.ChargeCurrentRequest, src.ChargeCurrentRequest)
	copyPtr(&dst.ChargeCurrentRequestMax, src.ChargeCurrentRequestMax)
	copyPtr(&dst.ConnChargeCable, src.ConnChargeCable)
	dst.Timestamp = src.Timestamp
	return dst
}

func cloneClimateState(src *ClimateState) *ClimateState {
	dst := &ClimateState{}
	copyPtr(&dst.InsideTemp, src.InsideTemp)
	copyPtr(&dst.OutsideTemp, src.OutsideTemp)
	copyPtr(&dst.DriverTempSetting, src.DriverTempSetting)
	copyPtr(&dst.PassengerTempSetting, src.PassengerTempSetting)
	copyPtr(&dst.FanStatus, src.FanStatus)
	copyPtr(&dst.IsClimateOn, src.IsClimateOn)
	copyPtr(&dst.IsPreconditioning, src.IsPreconditioning)
	copyPtr(&dst.IsFrontDefrosterOn, src.IsFrontDefrosterOn)
	copyPtr(&dst.IsRearDefrosterOn, src.IsRearDefrosterOn)
	copyPtr(&dst.ClimateKeeperMode, src.ClimateKeeperMode)
	copyPtr(&dst.BatteryHeater, src.BatteryHeater)
	copyPtr(&dst.BatteryHeaterNoPower, src.BatteryHeaterNoPower)
	copyPtr(&dst.ModuleTempMax, src.ModuleTempMax)
	copyPtr(&dst.ModuleTempMin, src.ModuleTempMin)
	dst.Timestamp = src.Timestamp
	return dst
}

func cloneVehicleState(src *VehicleState) *VehicleState {
	dst := &VehicleState{}
	copyPtr(&dst.Odometer, src.Odometer)
	copyPtr(&dst.Locked, src.Locked)
	copyPtr(&dst.SentryMode, src.SentryMode)
	copyPtr(&dst.IsUserPresent, src.IsUserPresent)
	copyPtr(&dst.CarVersion, src.CarVersion)
	copyPtr(&dst.CenterDisplayState, src.CenterDisplayState)
	copyPtr(&dst.DF, src.DF)
	copyPtr(&dst.DR, src.DR)
	copyPtr(&dst.PF, src.PF)
	copyPtr(&dst.PR, src.PR)
	copyPtr(&dst.FT, src.FT)
	copyPtr(&dst.RT, src.RT)
	copyPtr(&dst.FDWindow, src.FDWindow)
	copyPtr(&dst.FPWindow, src.FPWindow)
	copyPtr(&dst.RDWindow, src.RDWindow)
	copyPtr(&dst.RPWindow, src.RPWindow)
	if src.SoftwareUpdate != nil {
		su := *src.SoftwareUpdate
		dst.SoftwareUpdate = &su
	}
	copyPtr(&dst.TpmsPressureFL, src.TpmsPressureFL)
	copyPtr(&dst.TpmsPressureFR, src.TpmsPressureFR)
	copyPtr(&dst.TpmsPressureRL, src.TpmsPressureRL)
	copyPtr(&dst.TpmsPressureRR, src.TpmsPressureRR)
	copyPtr(&dst.VehicleName, src.VehicleName)
	dst.Timestamp = src.Timestamp
	return dst
}

func mergeDriveState(dst, src *DriveState) {
	copyPtr(&dst.Latitude, src.Latitude)
	copyPtr(&dst.Longitude, src.Longitude)
	copyPtr(&dst.Speed, src.Speed)
	copyPtr(&dst.Power, src.Power)
	copyPtr(&dst.Heading, src.Heading)
	copyPtr(&dst.ShiftState, src.ShiftState)
	copyPtr(&dst.GpsAsOf, src.GpsAsOf)
	copyPtr(&dst.DebugRawGear, src.DebugRawGear)
}

func mergeChargeState(dst, src *ChargeState) {
	copyPtr(&dst.BatteryLevel, src.BatteryLevel)
	copyPtr(&dst.BatteryRange, src.BatteryRange)
	copyPtr(&dst.EstBatteryRange, src.EstBatteryRange)
	copyPtr(&dst.IdealBatteryRange, src.IdealBatteryRange)
	copyPtr(&dst.ChargingState, src.ChargingState)
	copyPtr(&dst.ChargeLimitSOC, src.ChargeLimitSOC)
	copyPtr(&dst.ChargerPower, src.ChargerPower)
	copyPtr(&dst.ChargerVoltage, src.ChargerVoltage)
	copyPtr(&dst.ChargerActualCurrent, src.ChargerActualCurrent)
	copyPtr(&dst.ChargerPilotCurrent, src.ChargerPilotCurrent)
	copyPtr(&dst.ChargerPhases, src.ChargerPhases)
	copyPtr(&dst.ChargeRate, src.ChargeRate)
	copyPtr(&dst.ChargeEnergyAdded, src.ChargeEnergyAdded)
	copyPtr(&dst.ChargeEnergyUsedAC, src.ChargeEnergyUsedAC)
	copyPtr(&dst.ChargePortDoorOpen, src.ChargePortDoorOpen)
	copyPtr(&dst.TimeToFullCharge, src.TimeToFullCharge)
	copyPtr(&dst.BatteryHeaterOn, src.BatteryHeaterOn)
	copyPtr(&dst.NotEnoughPowerToHeat, src.NotEnoughPowerToHeat)
	copyPtr(&dst.FastChargerPresent, src.FastChargerPresent)
	copyPtr(&dst.FastChargerType, src.FastChargerType)
	copyPtr(&dst.FastChargerBrand, src.FastChargerBrand)
	copyPtr(&dst.ChargeCurrentRequest, src.ChargeCurrentRequest)
	copyPtr(&dst.ChargeCurrentRequestMax, src.ChargeCurrentRequestMax)
	copyPtr(&dst.ConnChargeCable, src.ConnChargeCable)
}

func mergeClimateState(dst, src *ClimateState) {
	copyPtr(&dst.InsideTemp, src.InsideTemp)
	copyPtr(&dst.OutsideTemp, src.OutsideTemp)
	copyPtr(&dst.DriverTempSetting, src.DriverTempSetting)
	copyPtr(&dst.PassengerTempSetting, src.PassengerTempSetting)
	copyPtr(&dst.FanStatus, src.FanStatus)
	copyPtr(&dst.IsClimateOn, src.IsClimateOn)
	copyPtr(&dst.IsFrontDefrosterOn, src.IsFrontDefrosterOn)
	copyPtr(&dst.IsRearDefrosterOn, src.IsRearDefrosterOn)
	copyPtr(&dst.ClimateKeeperMode, src.ClimateKeeperMode)
	copyPtr(&dst.BatteryHeater, src.BatteryHeater)
	copyPtr(&dst.BatteryHeaterNoPower, src.BatteryHeaterNoPower)
	copyPtr(&dst.ModuleTempMax, src.ModuleTempMax)
	copyPtr(&dst.ModuleTempMin, src.ModuleTempMin)
}

func mergeVehicleState(dst, src *VehicleState) {
	copyPtr(&dst.Odometer, src.Odometer)
	copyPtr(&dst.Locked, src.Locked)
	copyPtr(&dst.SentryMode, src.SentryMode)
	copyPtr(&dst.TpmsPressureFL, src.TpmsPressureFL)
	copyPtr(&dst.TpmsPressureFR, src.TpmsPressureFR)
	copyPtr(&dst.TpmsPressureRL, src.TpmsPressureRL)
	copyPtr(&dst.TpmsPressureRR, src.TpmsPressureRR)
}

// CarryTelemetryOnlyFields copies telemetry-only fields (json:"-") from prev
// into dst when dst does not already have a value. These fields never appear
// in REST API responses, so they would be lost when the accumulator is rebuilt
// from a REST snapshot.
func CarryTelemetryOnlyFields(dst, prev *VehicleData) {
	if dst == nil || prev == nil {
		return
	}
	if prev.ClimateState != nil {
		if dst.ClimateState == nil {
			dst.ClimateState = &ClimateState{}
		}
		carryPtr(&dst.ClimateState.ModuleTempMax, prev.ClimateState.ModuleTempMax)
		carryPtr(&dst.ClimateState.ModuleTempMin, prev.ClimateState.ModuleTempMin)
	}
	if prev.ChargeState != nil {
		if dst.ChargeState == nil {
			dst.ChargeState = &ChargeState{}
		}
		carryPtr(&dst.ChargeState.ChargeEnergyUsedAC, prev.ChargeState.ChargeEnergyUsedAC)
	}
}

// carryPtr copies src into *dst only when *dst is nil (i.e. REST didn't
// provide the field). If REST somehow provides the field, keep the REST value.
func carryPtr[T any](dst **T, src *T) {
	if *dst == nil && src != nil {
		v := *src
		*dst = &v
	}
}

// copyPtr copies the value behind src into a new allocation at *dst.
// This avoids sharing the underlying memory between accumulator state and
// incoming event data.
func copyPtr[T any](dst **T, src *T) {
	if src != nil {
		v := *src
		*dst = &v
	}
}
