package telemetry

import (
	"context"
	"log/slog"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	fleetmessages "github.com/teslamotors/fleet-telemetry/messages"
	fleetprotos "github.com/teslamotors/fleet-telemetry/protos"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"
)

func TestEventFromVehiclePayload(t *testing.T) {
	t.Parallel()

	payload := &fleetprotos.Payload{
		Vin:       "5YJ3E1EA1PF000000",
		CreatedAt: timestamppb.New(time.Date(2026, 3, 27, 10, 0, 0, 0, time.UTC)),
		Data: []*fleetprotos.Datum{
			{Key: fleetprotos.Field_Location, Value: &fleetprotos.Value{Value: &fleetprotos.Value_LocationValue{LocationValue: &fleetprotos.LocationValue{Latitude: 31.23, Longitude: 121.47}}}},
			{Key: fleetprotos.Field_VehicleSpeed, Value: &fleetprotos.Value{Value: &fleetprotos.Value_IntValue{IntValue: 66}}},
			{Key: fleetprotos.Field_Gear, Value: &fleetprotos.Value{Value: &fleetprotos.Value_ShiftStateValue{ShiftStateValue: fleetprotos.ShiftState_ShiftStateD}}},
			{Key: fleetprotos.Field_BatteryLevel, Value: &fleetprotos.Value{Value: &fleetprotos.Value_IntValue{IntValue: 80}}},
			{Key: fleetprotos.Field_DetailedChargeState, Value: &fleetprotos.Value{Value: &fleetprotos.Value_DetailedChargeStateValue{DetailedChargeStateValue: fleetprotos.DetailedChargeStateValue_DetailedChargeStateCharging}}},
			{Key: fleetprotos.Field_DCChargingPower, Value: &fleetprotos.Value{Value: &fleetprotos.Value_IntValue{IntValue: 120}}},
			{Key: fleetprotos.Field_Odometer, Value: &fleetprotos.Value{Value: &fleetprotos.Value_DoubleValue{DoubleValue: 1234.5}}},
			{Key: fleetprotos.Field_Locked, Value: &fleetprotos.Value{Value: &fleetprotos.Value_BooleanValue{BooleanValue: true}}},
			{Key: fleetprotos.Field_HvacPower, Value: &fleetprotos.Value{Value: &fleetprotos.Value_HvacPowerValue{HvacPowerValue: fleetprotos.HvacPowerState_HvacPowerStateOn}}},
			{Key: fleetprotos.Field_HvacLeftTemperatureRequest, Value: &fleetprotos.Value{Value: &fleetprotos.Value_DoubleValue{DoubleValue: 22}}},
			{Key: fleetprotos.Field_ModuleTempMax, Value: &fleetprotos.Value{Value: &fleetprotos.Value_DoubleValue{DoubleValue: 32.5}}},
			{Key: fleetprotos.Field_ModuleTempMin, Value: &fleetprotos.Value{Value: &fleetprotos.Value_DoubleValue{DoubleValue: 28.3}}},
		},
	}

	event, err := EventFromVehiclePayload(payload, "")
	if err != nil {
		t.Fatalf("EventFromVehiclePayload() error = %v", err)
	}
	if event.VIN != "5YJ3E1EA1PF000000" {
		t.Fatalf("VIN = %q", event.VIN)
	}
	if event.VehicleData.DriveState == nil || event.VehicleData.DriveState.Speed == nil || *event.VehicleData.DriveState.Speed != 66 {
		t.Fatalf("DriveState.Speed not parsed: %+v", event.VehicleData.DriveState)
	}
	if event.VehicleData.ChargeState == nil || event.VehicleData.ChargeState.ChargingState == nil || *event.VehicleData.ChargeState.ChargingState != "Charging" {
		t.Fatalf("ChargeState not parsed: %+v", event.VehicleData.ChargeState)
	}
	if event.VehicleData.VehicleState == nil || event.VehicleData.VehicleState.Odometer == nil || *event.VehicleData.VehicleState.Odometer != 1234.5 {
		t.Fatalf("VehicleState not parsed: %+v", event.VehicleData.VehicleState)
	}
	if event.VehicleData.ClimateState == nil || event.VehicleData.ClimateState.IsClimateOn == nil || !*event.VehicleData.ClimateState.IsClimateOn {
		t.Fatalf("ClimateState not parsed: %+v", event.VehicleData.ClimateState)
	}
	cl := event.VehicleData.ClimateState
	if cl.ModuleTempMax == nil || *cl.ModuleTempMax != 32.5 {
		t.Fatalf("ClimateState.ModuleTempMax = %v, want 32.5", cl.ModuleTempMax)
	}
	if cl.ModuleTempMin == nil || *cl.ModuleTempMin != 28.3 {
		t.Fatalf("ClimateState.ModuleTempMin = %v, want 28.3", cl.ModuleTempMin)
	}
}

func TestTelemetryWebSocketIngestsVehicleFrameAndRepliesAck(t *testing.T) {
	var mu sync.Mutex
	var received []Event
	handler := func(_ context.Context, event Event) error {
		mu.Lock()
		received = append(received, event)
		mu.Unlock()
		return nil
	}

	server := httptest.NewServer(NewHandler(handler, slog.Default()))
	defer server.Close()

	wsURL := "ws" + strings.TrimPrefix(server.URL, "http") + "/telemetry/tesla"
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("Dial() error = %v", err)
	}
	defer conn.Close()

	payload := &fleetprotos.Payload{
		CreatedAt: timestamppb.New(time.Date(2026, 3, 27, 10, 0, 0, 0, time.UTC)),
		Data: []*fleetprotos.Datum{
			{Key: fleetprotos.Field_Location, Value: &fleetprotos.Value{Value: &fleetprotos.Value_LocationValue{LocationValue: &fleetprotos.LocationValue{Latitude: 31.23, Longitude: 121.47}}}},
			{Key: fleetprotos.Field_VehicleSpeed, Value: &fleetprotos.Value{Value: &fleetprotos.Value_IntValue{IntValue: 60}}},
			{Key: fleetprotos.Field_Gear, Value: &fleetprotos.Value{Value: &fleetprotos.Value_ShiftStateValue{ShiftStateValue: fleetprotos.ShiftState_ShiftStateD}}},
		},
	}
	payloadBytes, err := proto.Marshal(payload)
	if err != nil {
		t.Fatalf("proto.Marshal() error = %v", err)
	}

	stream := &fleetmessages.StreamMessage{MessageTopic: []byte(fleetVehicleDataTopic), TXID: []byte("tx-1"), Payload: payloadBytes}
	stream.SetIdentity("vehicle", "5YJ3E1EA1PF000000")
	frameBytes, err := stream.ToBytes()
	if err != nil {
		t.Fatalf("ToBytes() error = %v", err)
	}
	if err := conn.WriteMessage(websocket.BinaryMessage, frameBytes); err != nil {
		t.Fatalf("WriteMessage() error = %v", err)
	}

	messageType, ackBytes, err := conn.ReadMessage()
	if err != nil {
		t.Fatalf("ReadMessage() error = %v", err)
	}
	if messageType != websocket.BinaryMessage {
		t.Fatalf("messageType = %d, want binary", messageType)
	}
	ack, err := fleetmessages.StreamAckMessageFromBytes(ackBytes)
	if err != nil {
		t.Fatalf("StreamAckMessageFromBytes() error = %v", err)
	}
	if string(ack.Txid()) != "tx-1" {
		t.Fatalf("ack txid = %q", string(ack.Txid()))
	}

	mu.Lock()
	defer mu.Unlock()
	if len(received) != 1 {
		t.Fatalf("received %d events, want 1", len(received))
	}
	if received[0].VIN != "5YJ3E1EA1PF000000" {
		t.Fatalf("VIN = %q, want 5YJ3E1EA1PF000000", received[0].VIN)
	}
	if received[0].VehicleData.DriveState == nil || received[0].VehicleData.DriveState.Speed == nil || *received[0].VehicleData.DriveState.Speed != 60 {
		t.Fatal("decoded event missing expected DriveState.Speed=60")
	}
}

func TestDecodeFleetTelemetryFrameRejectsMissingVIN(t *testing.T) {
	t.Parallel()

	payloadBytes, err := proto.Marshal(&fleetprotos.Payload{CreatedAt: timestamppb.Now()})
	if err != nil {
		t.Fatalf("proto.Marshal() error = %v", err)
	}
	stream := &fleetmessages.StreamMessage{MessageTopic: []byte(fleetVehicleDataTopic), TXID: []byte("tx-2"), Payload: payloadBytes}
	frameBytes, err := stream.ToBytes()
	if err != nil {
		t.Fatalf("ToBytes() error = %v", err)
	}
	_, err = DecodeFleetTelemetryFrame(frameBytes)
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestPackVoltageAndCurrentComputePower(t *testing.T) {
	t.Parallel()

	payload := &fleetprotos.Payload{
		Vin:       "5YJ3E1EA1PF000000",
		CreatedAt: timestamppb.Now(),
		Data: []*fleetprotos.Datum{
			{Key: fleetprotos.Field_PackVoltage, Value: &fleetprotos.Value{Value: &fleetprotos.Value_DoubleValue{DoubleValue: 400.0}}},
			{Key: fleetprotos.Field_PackCurrent, Value: &fleetprotos.Value{Value: &fleetprotos.Value_DoubleValue{DoubleValue: -75.5}}},
		},
	}

	event, err := EventFromVehiclePayload(payload, "")
	if err != nil {
		t.Fatalf("EventFromVehiclePayload() error = %v", err)
	}
	ds := event.VehicleData.DriveState
	if ds == nil || ds.Power == nil {
		t.Fatal("DriveState.Power is nil")
	}
	want := -30 // 400 * -75.5 / 1000 = -30.2 → rounded to -30
	if *ds.Power != want {
		t.Fatalf("Power = %d, want %d", *ds.Power, want)
	}
}

func TestChargingEnergyInComputesChargeEnergyAdded(t *testing.T) {
	t.Parallel()

	payload := &fleetprotos.Payload{
		Vin:       "5YJ3E1EA1PF000000",
		CreatedAt: timestamppb.Now(),
		Data: []*fleetprotos.Datum{
			{Key: fleetprotos.Field_DCChargingEnergyIn, Value: &fleetprotos.Value{Value: &fleetprotos.Value_DoubleValue{DoubleValue: 42.5}}},
			{Key: fleetprotos.Field_ACChargingEnergyIn, Value: &fleetprotos.Value{Value: &fleetprotos.Value_DoubleValue{DoubleValue: 0}}},
		},
	}

	event, err := EventFromVehiclePayload(payload, "")
	if err != nil {
		t.Fatalf("EventFromVehiclePayload() error = %v", err)
	}
	cs := event.VehicleData.ChargeState
	if cs == nil || cs.ChargeEnergyAdded == nil {
		t.Fatal("ChargeState.ChargeEnergyAdded is nil")
	}
	if *cs.ChargeEnergyAdded != 42.5 {
		t.Fatalf("ChargeEnergyAdded = %f, want 42.5", *cs.ChargeEnergyAdded)
	}
	// AC=0 should still be stored (non-nil) in ChargeEnergyUsedAC
	if cs.ChargeEnergyUsedAC == nil {
		t.Fatal("ChargeEnergyUsedAC is nil, want 0")
	}
	if *cs.ChargeEnergyUsedAC != 0 {
		t.Fatalf("ChargeEnergyUsedAC = %f, want 0", *cs.ChargeEnergyUsedAC)
	}
}

func TestChargingEnergyNotSummed(t *testing.T) {
	t.Parallel()

	payload := &fleetprotos.Payload{
		Vin:       "5YJ3E1EA1PF000000",
		CreatedAt: timestamppb.Now(),
		Data: []*fleetprotos.Datum{
			{Key: fleetprotos.Field_DCChargingEnergyIn, Value: &fleetprotos.Value{Value: &fleetprotos.Value_DoubleValue{DoubleValue: 15.36}}},
			{Key: fleetprotos.Field_ACChargingEnergyIn, Value: &fleetprotos.Value{Value: &fleetprotos.Value_DoubleValue{DoubleValue: 16.18}}},
		},
	}

	event, err := EventFromVehiclePayload(payload, "")
	if err != nil {
		t.Fatalf("EventFromVehiclePayload() error = %v", err)
	}
	cs := event.VehicleData.ChargeState
	if cs == nil || cs.ChargeEnergyAdded == nil {
		t.Fatal("ChargeState.ChargeEnergyAdded is nil")
	}
	// DCChargingEnergyIn = battery-side, used as ChargeEnergyAdded (not summed with AC)
	if *cs.ChargeEnergyAdded != 15.36 {
		t.Fatalf("ChargeEnergyAdded = %f, want 15.36 (DC only, not DC+AC)", *cs.ChargeEnergyAdded)
	}
	// ACChargingEnergyIn = wall-side, stored separately
	if cs.ChargeEnergyUsedAC == nil || *cs.ChargeEnergyUsedAC != 16.18 {
		t.Fatalf("ChargeEnergyUsedAC = %v, want 16.18", cs.ChargeEnergyUsedAC)
	}
}

func TestACChargingEnergyIgnoredWhenFastChargerPresent(t *testing.T) {
	t.Parallel()

	payload := &fleetprotos.Payload{
		Vin:       "5YJ3E1EA1PF000000",
		CreatedAt: timestamppb.Now(),
		Data: []*fleetprotos.Datum{
			{Key: fleetprotos.Field_FastChargerPresent, Value: &fleetprotos.Value{Value: &fleetprotos.Value_BooleanValue{BooleanValue: true}}},
			{Key: fleetprotos.Field_DCChargingEnergyIn, Value: &fleetprotos.Value{Value: &fleetprotos.Value_DoubleValue{DoubleValue: 20}}},
			{Key: fleetprotos.Field_ACChargingEnergyIn, Value: &fleetprotos.Value{Value: &fleetprotos.Value_DoubleValue{DoubleValue: 25}}},
		},
	}

	event, err := EventFromVehiclePayload(payload, "")
	if err != nil {
		t.Fatalf("EventFromVehiclePayload() error = %v", err)
	}
	cs := event.VehicleData.ChargeState
	if cs == nil || cs.ChargeEnergyAdded == nil || *cs.ChargeEnergyAdded != 20 {
		t.Fatalf("ChargeEnergyAdded = %v, want 20 kWh battery-side", cs.ChargeEnergyAdded)
	}
	if cs.ChargeEnergyUsedAC != nil {
		t.Fatalf("ChargeEnergyUsedAC = %v, want nil (Tesla: ignore ACChargingEnergyIn during DC charging)", cs.ChargeEnergyUsedAC)
	}
}

func TestACChargingEnergyIgnoredWhenDCChargingPowerPositive(t *testing.T) {
	t.Parallel()

	payload := &fleetprotos.Payload{
		Vin:       "5YJ3E1EA1PF000000",
		CreatedAt: timestamppb.Now(),
		Data: []*fleetprotos.Datum{
			{Key: fleetprotos.Field_DCChargingPower, Value: &fleetprotos.Value{Value: &fleetprotos.Value_IntValue{IntValue: 72}}},
			{Key: fleetprotos.Field_DCChargingEnergyIn, Value: &fleetprotos.Value{Value: &fleetprotos.Value_DoubleValue{DoubleValue: 12.3}}},
			{Key: fleetprotos.Field_ACChargingEnergyIn, Value: &fleetprotos.Value{Value: &fleetprotos.Value_DoubleValue{DoubleValue: 50}}},
		},
	}

	event, err := EventFromVehiclePayload(payload, "")
	if err != nil {
		t.Fatalf("EventFromVehiclePayload() error = %v", err)
	}
	cs := event.VehicleData.ChargeState
	if cs == nil || cs.ChargeEnergyUsedAC != nil {
		t.Fatalf("ChargeEnergyUsedAC = %v, want nil when DCChargingPower > 0", cs.ChargeEnergyUsedAC)
	}
}

func TestModuleTempMaxMinParsed(t *testing.T) {
	t.Parallel()

	payload := &fleetprotos.Payload{
		Vin:       "5YJ3E1EA1PF000000",
		CreatedAt: timestamppb.Now(),
		Data: []*fleetprotos.Datum{
			{Key: fleetprotos.Field_ModuleTempMax, Value: &fleetprotos.Value{Value: &fleetprotos.Value_FloatValue{FloatValue: 35.2}}},
			{Key: fleetprotos.Field_ModuleTempMin, Value: &fleetprotos.Value{Value: &fleetprotos.Value_FloatValue{FloatValue: 30.8}}},
		},
	}

	event, err := EventFromVehiclePayload(payload, "")
	if err != nil {
		t.Fatalf("EventFromVehiclePayload() error = %v", err)
	}
	cl := event.VehicleData.ClimateState
	if cl == nil {
		t.Fatal("ClimateState is nil")
	}
	if cl.ModuleTempMax == nil {
		t.Fatal("ModuleTempMax is nil")
	}
	const epsilon = 0.01
	if diff := *cl.ModuleTempMax - 35.2; diff > epsilon || diff < -epsilon {
		t.Fatalf("ModuleTempMax = %f, want ~35.2", *cl.ModuleTempMax)
	}
	if cl.ModuleTempMin == nil {
		t.Fatal("ModuleTempMin is nil")
	}
	if diff := *cl.ModuleTempMin - 30.8; diff > epsilon || diff < -epsilon {
		t.Fatalf("ModuleTempMin = %f, want ~30.8", *cl.ModuleTempMin)
	}
}

func TestChargingCableTypeMapsToConnChargeCable(t *testing.T) {
	t.Parallel()

	payload := &fleetprotos.Payload{
		Vin:       "5YJ3E1EA1PF000000",
		CreatedAt: timestamppb.Now(),
		Data: []*fleetprotos.Datum{
			{Key: fleetprotos.Field_ChargingCableType, Value: &fleetprotos.Value{Value: &fleetprotos.Value_CableTypeValue{CableTypeValue: fleetprotos.CableType_CableTypeIEC}}},
		},
	}

	event, err := EventFromVehiclePayload(payload, "")
	if err != nil {
		t.Fatalf("EventFromVehiclePayload() error = %v", err)
	}
	cs := event.VehicleData.ChargeState
	if cs == nil || cs.ConnChargeCable == nil {
		t.Fatal("ChargeState.ConnChargeCable is nil")
	}
	if *cs.ConnChargeCable != "IEC" {
		t.Fatalf("ConnChargeCable = %q, want IEC", *cs.ConnChargeCable)
	}
}
