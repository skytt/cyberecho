package telemetry

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	fleetmessages "github.com/teslamotors/fleet-telemetry/messages"
	fleetprotos "github.com/teslamotors/fleet-telemetry/protos"
	"google.golang.org/protobuf/proto"

	"github.com/skytt/cyberecho/server/internal/consts"
	"github.com/skytt/cyberecho/server/internal/tesla"
)

const fleetVehicleDataTopic = "V"

type FleetTelemetryFrame struct {
	Message *fleetmessages.StreamMessage
	Topic   string
	TXID    string
	Payload *fleetprotos.Payload
	Event   Event
}

func DecodeFleetTelemetryFrame(frame []byte) (*FleetTelemetryFrame, error) {
	msg, err := fleetmessages.StreamMessageFromBytes(frame)
	if err != nil {
		return nil, fmt.Errorf("decode fleet telemetry stream: %w", err)
	}

	decoded := &FleetTelemetryFrame{
		Message: msg,
		Topic:   msg.Topic(),
		TXID:    string(msg.TXID),
	}
	if decoded.Topic != fleetVehicleDataTopic {
		return decoded, nil
	}

	payload := &fleetprotos.Payload{}
	if err := proto.Unmarshal(msg.Payload, payload); err != nil {
		return nil, fmt.Errorf("unmarshal vehicle data payload: %w", err)
	}
	event, err := EventFromVehiclePayload(payload, string(msg.DeviceID))
	if err != nil {
		return nil, err
	}
	decoded.Payload = payload
	decoded.Event = event
	return decoded, nil
}

func BuildFleetTelemetryAck(msg *fleetmessages.StreamMessage) ([]byte, error) {
	ack := &fleetmessages.StreamAckMessage{
		TXID:         msg.TXID,
		MessageTopic: msg.MessageTopic,
		EnvMessageID: msg.EnvMessageID,
	}
	return ack.ToBytes()
}

func BuildFleetTelemetryError(msg *fleetmessages.StreamMessage, err error) ([]byte, error) {
	resp := &fleetmessages.StreamMessage{
		TXID:    msg.TXID,
		Payload: []byte(err.Error()),
	}
	return resp.ToBytes()
}

func EventFromVehiclePayload(payload *fleetprotos.Payload, fallbackVIN string) (Event, error) {
	vin := strings.TrimSpace(payload.GetVin())
	if vin == "" {
		vin = strings.TrimSpace(fallbackVIN)
	}
	if vin == "" {
		return Event{}, fmt.Errorf("vehicle data payload missing vin")
	}

	ts := time.Now().UTC()
	if payload.GetCreatedAt() != nil {
		ts = payload.GetCreatedAt().AsTime().UTC()
	}

	decoder := &vehiclePayloadDecoder{
		vehicleData: &tesla.VehicleData{
			Vehicle: tesla.Vehicle{VIN: vin, State: consts.VehicleStateOnline},
		},
		timestamp: ts,
	}
	for _, datum := range payload.GetData() {
		decoder.applyDatum(datum)
	}
	decoder.finalize()

	return Event{
		VIN:          vin,
		Timestamp:    ts,
		VehicleState: consts.VehicleStateOnline,
		VehicleData:  decoder.vehicleData,
	}, nil
}

type vehiclePayloadDecoder struct {
	vehicleData            *tesla.VehicleData
	timestamp              time.Time
	hasDetailedChargeState bool
	packVoltage            *float64
	packCurrent            *float64
	dcChargingEnergyIn     *float64
	acChargingEnergyIn     *float64
	dcChargingPowerKW      *int
}

func (d *vehiclePayloadDecoder) applyDatum(datum *fleetprotos.Datum) {
	if datum == nil || datum.Value == nil {
		return
	}

	switch datum.GetKey() {
	case fleetprotos.Field_Location:
		loc := datum.GetValue().GetLocationValue()
		if loc == nil {
			return
		}
		drive := d.ensureDriveState()
		drive.Latitude = float64Ptr(loc.GetLatitude())
		drive.Longitude = float64Ptr(loc.GetLongitude())
		gpsAsOf := d.timestamp.Unix()
		drive.GpsAsOf = &gpsAsOf
	case fleetprotos.Field_GpsHeading:
		if value, ok := protoInt(datum.GetValue()); ok {
			d.ensureDriveState().Heading = intValuePtr(value)
		}
	case fleetprotos.Field_VehicleSpeed:
		// Tesla docs: VehicleSpeed is in miles per hour (matches Owner vehicle_data).
		if value, ok := protoInt(datum.GetValue()); ok {
			d.ensureDriveState().Speed = intValuePtr(value)
		}
	case fleetprotos.Field_Gear:
		raw := datum.GetValue().GetShiftStateValue()
		if value := protoShiftState(datum.GetValue()); value != "" {
			d.ensureDriveState().ShiftState = stringPtr(value)
		} else {
			// Gear datum present but filtered (Unknown/Invalid/SNA).
			// Store raw int so collector can diagnose missing ShiftState.
			d.ensureDriveState().DebugRawGear = intValuePtr(int(raw))
		}
	case fleetprotos.Field_BatteryLevel:
		if value, ok := protoInt(datum.GetValue()); ok {
			d.ensureChargeState().BatteryLevel = intValuePtr(value)
		}
	case fleetprotos.Field_RatedRange:
		if value, ok := protoFloat64(datum.GetValue()); ok {
			d.ensureChargeState().BatteryRange = float64Ptr(value)
		}
	case fleetprotos.Field_EstBatteryRange:
		if value, ok := protoFloat64(datum.GetValue()); ok {
			d.ensureChargeState().EstBatteryRange = float64Ptr(value)
		}
	case fleetprotos.Field_IdealBatteryRange:
		if value, ok := protoFloat64(datum.GetValue()); ok {
			d.ensureChargeState().IdealBatteryRange = float64Ptr(value)
		}
	case fleetprotos.Field_DetailedChargeState:
		if value := protoDetailedChargeState(datum.GetValue()); value != "" {
			d.ensureChargeState().ChargingState = stringPtr(value)
			d.hasDetailedChargeState = true
		}
	case fleetprotos.Field_ChargeState:
		if d.hasDetailedChargeState {
			return
		}
		if value := protoChargingState(datum.GetValue()); value != "" {
			d.ensureChargeState().ChargingState = stringPtr(value)
		}
	case fleetprotos.Field_ChargeLimitSoc:
		if value, ok := protoInt(datum.GetValue()); ok {
			d.ensureChargeState().ChargeLimitSOC = intValuePtr(value)
		}
	case fleetprotos.Field_DCChargingPower:
		if value, ok := protoInt(datum.GetValue()); ok {
			d.dcChargingPowerKW = intValuePtr(value)
			charge := d.ensureChargeState()
			if charge.ChargerPower == nil || value > *charge.ChargerPower {
				charge.ChargerPower = intValuePtr(value)
			}
		}
	case fleetprotos.Field_ACChargingPower:
		if value, ok := protoInt(datum.GetValue()); ok {
			charge := d.ensureChargeState()
			if charge.ChargerPower == nil || value > *charge.ChargerPower {
				charge.ChargerPower = intValuePtr(value)
			}
		}
	case fleetprotos.Field_ChargerVoltage:
		if value, ok := protoInt(datum.GetValue()); ok {
			d.ensureChargeState().ChargerVoltage = intValuePtr(value)
		}
	case fleetprotos.Field_ChargeCurrentRequest:
		if value, ok := protoInt(datum.GetValue()); ok {
			charge := d.ensureChargeState()
			charge.ChargerActualCurrent = intValuePtr(value)
			charge.ChargeCurrentRequest = intValuePtr(value)
		}
	case fleetprotos.Field_ChargeCurrentRequestMax:
		if value, ok := protoInt(datum.GetValue()); ok {
			charge := d.ensureChargeState()
			charge.ChargerPilotCurrent = intValuePtr(value)
			charge.ChargeCurrentRequestMax = intValuePtr(value)
		}
	case fleetprotos.Field_ChargerPhases:
		if value, ok := protoInt(datum.GetValue()); ok {
			d.ensureChargeState().ChargerPhases = intValuePtr(value)
		}
	case fleetprotos.Field_ChargePortDoorOpen:
		if value, ok := protoBool(datum.GetValue()); ok {
			d.ensureChargeState().ChargePortDoorOpen = boolPtr(value)
		}
	case fleetprotos.Field_ChargeRateMilePerHour:
		if value, ok := protoFloat64(datum.GetValue()); ok {
			d.ensureChargeState().ChargeRate = float64Ptr(value)
		}
	case fleetprotos.Field_TimeToFullCharge:
		if value, ok := protoFloat64(datum.GetValue()); ok {
			d.ensureChargeState().TimeToFullCharge = float64Ptr(value)
		}
	case fleetprotos.Field_BatteryHeaterOn:
		if value, ok := protoBool(datum.GetValue()); ok {
			d.ensureChargeState().BatteryHeaterOn = boolPtr(value)
			climate := d.ensureClimateState()
			climate.BatteryHeater = boolPtr(value)
		}
	case fleetprotos.Field_NotEnoughPowerToHeat:
		if value, ok := protoBool(datum.GetValue()); ok {
			d.ensureChargeState().NotEnoughPowerToHeat = boolPtr(value)
			climate := d.ensureClimateState()
			climate.BatteryHeaterNoPower = boolPtr(value)
		}
	case fleetprotos.Field_FastChargerPresent:
		if value, ok := protoBool(datum.GetValue()); ok {
			d.ensureChargeState().FastChargerPresent = boolPtr(value)
		}
	case fleetprotos.Field_FastChargerType:
		if value := protoFastCharger(datum.GetValue()); value != "" {
			charge := d.ensureChargeState()
			charge.FastChargerType = stringPtr(value)
			charge.FastChargerBrand = stringPtr(value)
		}
	case fleetprotos.Field_InsideTemp:
		if value, ok := protoFloat64(datum.GetValue()); ok {
			d.ensureClimateState().InsideTemp = float64Ptr(value)
		}
	case fleetprotos.Field_OutsideTemp:
		if value, ok := protoFloat64(datum.GetValue()); ok {
			d.ensureClimateState().OutsideTemp = float64Ptr(value)
		}
	case fleetprotos.Field_HvacLeftTemperatureRequest:
		if value, ok := protoFloat64(datum.GetValue()); ok {
			d.ensureClimateState().DriverTempSetting = float64Ptr(value)
		}
	case fleetprotos.Field_HvacRightTemperatureRequest:
		if value, ok := protoFloat64(datum.GetValue()); ok {
			d.ensureClimateState().PassengerTempSetting = float64Ptr(value)
		}
	case fleetprotos.Field_HvacFanStatus:
		if value, ok := protoInt(datum.GetValue()); ok {
			d.ensureClimateState().FanStatus = intValuePtr(value)
		}
	case fleetprotos.Field_HvacPower:
		if value, ok := protoHvacPowerEnabled(datum.GetValue()); ok {
			d.ensureClimateState().IsClimateOn = boolPtr(value)
		}
	case fleetprotos.Field_DefrostMode:
		if value, ok := protoDefrostEnabled(datum.GetValue()); ok {
			d.ensureClimateState().IsFrontDefrosterOn = boolPtr(value)
		}
	case fleetprotos.Field_RearDefrostEnabled:
		if value, ok := protoBool(datum.GetValue()); ok {
			d.ensureClimateState().IsRearDefrosterOn = boolPtr(value)
		}
	case fleetprotos.Field_ClimateKeeperMode:
		if value := protoClimateKeeperMode(datum.GetValue()); value != "" {
			climate := d.ensureClimateState()
			climate.ClimateKeeperMode = stringPtr(value)
			if enabled := value != "Off"; climate.IsClimateOn == nil || enabled {
				climate.IsClimateOn = boolPtr(enabled)
			}
		}
	case fleetprotos.Field_Odometer:
		if value, ok := protoFloat64(datum.GetValue()); ok {
			d.ensureVehicleState().Odometer = float64Ptr(value)
		}
	case fleetprotos.Field_Locked:
		if value, ok := protoBool(datum.GetValue()); ok {
			d.ensureVehicleState().Locked = boolPtr(value)
		}
	case fleetprotos.Field_SentryMode:
		if value, ok := protoSentryModeEnabled(datum.GetValue()); ok {
			d.ensureVehicleState().SentryMode = boolPtr(value)
		}
	case fleetprotos.Field_TpmsPressureFl:
		if value, ok := protoFloat64(datum.GetValue()); ok {
			d.ensureVehicleState().TpmsPressureFL = float64Ptr(value)
		}
	case fleetprotos.Field_TpmsPressureFr:
		if value, ok := protoFloat64(datum.GetValue()); ok {
			d.ensureVehicleState().TpmsPressureFR = float64Ptr(value)
		}
	case fleetprotos.Field_TpmsPressureRl:
		if value, ok := protoFloat64(datum.GetValue()); ok {
			d.ensureVehicleState().TpmsPressureRL = float64Ptr(value)
		}
	case fleetprotos.Field_TpmsPressureRr:
		if value, ok := protoFloat64(datum.GetValue()); ok {
			d.ensureVehicleState().TpmsPressureRR = float64Ptr(value)
		}
	case fleetprotos.Field_PackVoltage:
		if value, ok := protoFloat64(datum.GetValue()); ok {
			d.packVoltage = float64Ptr(value)
		}
	case fleetprotos.Field_PackCurrent:
		if value, ok := protoFloat64(datum.GetValue()); ok {
			d.packCurrent = float64Ptr(value)
		}
	case fleetprotos.Field_DCChargingEnergyIn:
		if value, ok := protoFloat64(datum.GetValue()); ok {
			d.dcChargingEnergyIn = float64Ptr(value)
		}
	case fleetprotos.Field_ACChargingEnergyIn:
		if value, ok := protoFloat64(datum.GetValue()); ok {
			d.acChargingEnergyIn = float64Ptr(value)
		}
	case fleetprotos.Field_ChargingCableType:
		if value := protoCableType(datum.GetValue()); value != "" {
			d.ensureChargeState().ConnChargeCable = stringPtr(value)
		}
	case fleetprotos.Field_ModuleTempMax:
		if value, ok := protoFloat64(datum.GetValue()); ok {
			d.ensureClimateState().ModuleTempMax = float64Ptr(value)
		}
	case fleetprotos.Field_ModuleTempMin:
		if value, ok := protoFloat64(datum.GetValue()); ok {
			d.ensureClimateState().ModuleTempMin = float64Ptr(value)
		}
	}
}

func (d *vehiclePayloadDecoder) finalize() {
	if d.vehicleData.DriveState != nil && d.vehicleData.DriveState.GpsAsOf == nil {
		gpsAsOf := d.timestamp.Unix()
		d.vehicleData.DriveState.GpsAsOf = &gpsAsOf
	}
	if d.packVoltage != nil && d.packCurrent != nil {
		power := int(math.Round(*d.packVoltage * *d.packCurrent / 1000))
		d.ensureDriveState().Power = intValuePtr(power)
	}
	// DCChargingEnergyIn = battery-side kWh; reliable for both AC and DC (Tesla docs).
	// ACChargingEnergyIn = wall-side kWh from the charger; must be ignored during DC charging.
	// Previously we summed DC+AC, which roughly doubled AC session ChargeEnergyAdded.
	// See: https://developer.tesla.com/docs/fleet-api/fleet-telemetry/available-data
	if d.dcChargingEnergyIn != nil {
		d.ensureChargeState().ChargeEnergyAdded = float64Ptr(*d.dcChargingEnergyIn)
	}
	ignoreACWallEnergy := false
	if cs := d.vehicleData.ChargeState; cs != nil {
		if cs.FastChargerPresent != nil && *cs.FastChargerPresent {
			ignoreACWallEnergy = true
		}
	}
	if d.dcChargingPowerKW != nil && *d.dcChargingPowerKW > 0 {
		ignoreACWallEnergy = true
	}
	if d.acChargingEnergyIn != nil && !ignoreACWallEnergy {
		d.ensureChargeState().ChargeEnergyUsedAC = float64Ptr(*d.acChargingEnergyIn)
	}
}

func (d *vehiclePayloadDecoder) ensureDriveState() *tesla.DriveState {
	if d.vehicleData.DriveState == nil {
		d.vehicleData.DriveState = &tesla.DriveState{}
	}
	return d.vehicleData.DriveState
}

func (d *vehiclePayloadDecoder) ensureChargeState() *tesla.ChargeState {
	if d.vehicleData.ChargeState == nil {
		d.vehicleData.ChargeState = &tesla.ChargeState{}
	}
	return d.vehicleData.ChargeState
}

func (d *vehiclePayloadDecoder) ensureClimateState() *tesla.ClimateState {
	if d.vehicleData.ClimateState == nil {
		d.vehicleData.ClimateState = &tesla.ClimateState{}
	}
	return d.vehicleData.ClimateState
}

func (d *vehiclePayloadDecoder) ensureVehicleState() *tesla.VehicleState {
	if d.vehicleData.VehicleState == nil {
		d.vehicleData.VehicleState = &tesla.VehicleState{}
	}
	return d.vehicleData.VehicleState
}

func protoInt(v *fleetprotos.Value) (int, bool) {
	switch value := v.GetValue().(type) {
	case *fleetprotos.Value_IntValue:
		return int(value.IntValue), true
	case *fleetprotos.Value_LongValue:
		return int(value.LongValue), true
	case *fleetprotos.Value_FloatValue:
		return int(math.Round(float64(value.FloatValue))), true
	case *fleetprotos.Value_DoubleValue:
		return int(math.Round(value.DoubleValue)), true
	case *fleetprotos.Value_StringValue:
		parsed, err := strconv.Atoi(strings.TrimSpace(value.StringValue))
		return parsed, err == nil
	default:
		return 0, false
	}
}

func protoFloat64(v *fleetprotos.Value) (float64, bool) {
	switch value := v.GetValue().(type) {
	case *fleetprotos.Value_DoubleValue:
		return value.DoubleValue, true
	case *fleetprotos.Value_FloatValue:
		return float64(value.FloatValue), true
	case *fleetprotos.Value_IntValue:
		return float64(value.IntValue), true
	case *fleetprotos.Value_LongValue:
		return float64(value.LongValue), true
	case *fleetprotos.Value_StringValue:
		parsed, err := strconv.ParseFloat(strings.TrimSpace(value.StringValue), 64)
		return parsed, err == nil
	default:
		return 0, false
	}
}

func protoBool(v *fleetprotos.Value) (bool, bool) {
	switch value := v.GetValue().(type) {
	case *fleetprotos.Value_BooleanValue:
		return value.BooleanValue, true
	case *fleetprotos.Value_StringValue:
		parsed, err := strconv.ParseBool(strings.TrimSpace(value.StringValue))
		return parsed, err == nil
	case *fleetprotos.Value_IntValue:
		return value.IntValue != 0, true
	default:
		return false, false
	}
}

func protoShiftState(v *fleetprotos.Value) string {
	if shift := v.GetShiftStateValue(); shift != fleetprotos.ShiftState_ShiftStateUnknown && shift != fleetprotos.ShiftState_ShiftStateInvalid && shift != fleetprotos.ShiftState_ShiftStateSNA {
		return trimEnumPrefix(shift.String(), "ShiftState")
	}
	return ""
}

func protoChargingState(v *fleetprotos.Value) string {
	state := v.GetChargingValue()
	if state == fleetprotos.ChargingState_ChargeStateUnknown {
		return ""
	}
	return trimEnumPrefix(state.String(), "ChargeState")
}

func protoDetailedChargeState(v *fleetprotos.Value) string {
	state := v.GetDetailedChargeStateValue()
	if state == fleetprotos.DetailedChargeStateValue_DetailedChargeStateUnknown {
		return ""
	}
	return trimEnumPrefix(state.String(), "DetailedChargeState")
}

func protoFastCharger(v *fleetprotos.Value) string {
	charger := v.GetFastChargerValue()
	if charger == fleetprotos.FastCharger_FastChargerUnknown || charger == fleetprotos.FastCharger_FastChargerSNA {
		return ""
	}
	return trimEnumPrefix(charger.String(), "FastCharger")
}

func protoClimateKeeperMode(v *fleetprotos.Value) string {
	mode := v.GetClimateKeeperModeValue()
	if mode == fleetprotos.ClimateKeeperModeState_ClimateKeeperModeStateUnknown {
		return ""
	}
	return trimEnumPrefix(mode.String(), "ClimateKeeperModeState")
}

func protoHvacPowerEnabled(v *fleetprotos.Value) (bool, bool) {
	state := v.GetHvacPowerValue()
	if state == fleetprotos.HvacPowerState_HvacPowerStateUnknown {
		return false, false
	}
	return state != fleetprotos.HvacPowerState_HvacPowerStateOff, true
}

func protoDefrostEnabled(v *fleetprotos.Value) (bool, bool) {
	state := v.GetDefrostModeValue()
	if state == fleetprotos.DefrostModeState_DefrostModeStateUnknown {
		return false, false
	}
	return state != fleetprotos.DefrostModeState_DefrostModeStateOff, true
}

func protoCableType(v *fleetprotos.Value) string {
	ct := v.GetCableTypeValue()
	if ct == fleetprotos.CableType_CableTypeUnknown || ct == fleetprotos.CableType_CableTypeSNA {
		return ""
	}
	return trimEnumPrefix(ct.String(), "CableType")
}

func protoSentryModeEnabled(v *fleetprotos.Value) (bool, bool) {
	state := v.GetSentryModeStateValue()
	if state == fleetprotos.SentryModeState_SentryModeStateUnknown {
		return false, false
	}
	return state != fleetprotos.SentryModeState_SentryModeStateOff, true
}

func trimEnumPrefix(value string, prefix string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	value = strings.TrimPrefix(value, prefix)
	if value == "" || value == "Unknown" || value == "SNA" || value == "Invalid" {
		return ""
	}
	return value
}

func stringPtr(v string) *string    { return &v }
func boolPtr(v bool) *bool          { return &v }
func intValuePtr(v int) *int        { return &v }
func float64Ptr(v float64) *float64 { return &v }
