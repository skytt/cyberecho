package collector

import (
	"context"
	"log/slog"
	"testing"
	"time"

	"github.com/skytt/cyberecho/server/internal/model"
	"github.com/skytt/cyberecho/server/internal/tesla"
)

func TestAccumulatorMergesPartialSnapshots(t *testing.T) {
	t.Parallel()
	acc := &vehicleAccumulator{}

	lat := 31.23
	lng := 121.47
	merged1 := acc.Merge(&tesla.VehicleData{
		DriveState: &tesla.DriveState{Latitude: &lat, Longitude: &lng},
	})
	if merged1.DriveState == nil || merged1.DriveState.Latitude == nil {
		t.Fatal("should have latitude after first merge")
	}
	if merged1.ChargeState != nil {
		t.Fatal("should not have charge state yet")
	}

	charging := "Charging"
	power := 7
	merged2 := acc.Merge(&tesla.VehicleData{
		ChargeState: &tesla.ChargeState{ChargingState: &charging, ChargerPower: &power},
	})
	if merged2.DriveState == nil || merged2.DriveState.Latitude == nil {
		t.Fatal("latitude should persist from event 1")
	}
	if !isCharging(merged2) {
		t.Fatal("should be charging after event 2")
	}

	speed := 0
	merged3 := acc.Merge(&tesla.VehicleData{
		DriveState: &tesla.DriveState{Speed: &speed},
	})
	if !isCharging(merged3) {
		t.Fatal("charging should persist through non-charge event")
	}
}

func TestAccumulatorReset(t *testing.T) {
	t.Parallel()
	acc := &vehicleAccumulator{}

	charging := "Charging"
	acc.Merge(&tesla.VehicleData{
		ChargeState: &tesla.ChargeState{ChargingState: &charging},
	})
	acc.Reset()

	merged := acc.Merge(&tesla.VehicleData{
		DriveState: &tesla.DriveState{Speed: intPtr(0)},
	})
	if isCharging(merged) {
		t.Fatal("charging should not persist after reset")
	}
}

func TestAccumulatorCloneIsolation(t *testing.T) {
	t.Parallel()
	acc := &vehicleAccumulator{}

	lat := 31.0
	acc.Merge(&tesla.VehicleData{
		DriveState: &tesla.DriveState{Latitude: &lat},
	})

	merged := acc.Merge(nil)
	newLat := 99.0
	merged.DriveState.Latitude = &newLat

	fresh := acc.Merge(nil)
	if *fresh.DriveState.Latitude == newLat {
		t.Fatal("replacing pointer in returned clone should not affect accumulator")
	}
}

func TestAccumulatorValueMutationIsolation(t *testing.T) {
	t.Parallel()
	acc := &vehicleAccumulator{}

	lat := 31.0
	acc.Merge(&tesla.VehicleData{
		DriveState: &tesla.DriveState{Latitude: &lat},
	})

	merged := acc.Merge(nil)
	*merged.DriveState.Latitude = 99.0

	fresh := acc.Merge(nil)
	if *fresh.DriveState.Latitude == 99.0 {
		t.Fatal("mutating value through returned pointer should not affect accumulator")
	}
}

func TestAccumulatorInputIsolation(t *testing.T) {
	t.Parallel()
	acc := &vehicleAccumulator{}

	lat := 31.0
	input := &tesla.VehicleData{
		DriveState: &tesla.DriveState{Latitude: &lat},
	}
	acc.Merge(input)

	*input.DriveState.Latitude = 99.0

	fresh := acc.Merge(nil)
	if *fresh.DriveState.Latitude == 99.0 {
		t.Fatal("mutating input after merge should not affect accumulator")
	}
}

func intPtr(v int) *int { return &v }

// feedTelemetry sends a telemetry event and runs one tick of the unified state
// machine, mirroring the actual runtime flow.
func feedTelemetry(c *Collector, ctx context.Context, te TelemetryEvent) {
	c.handleTelemetryEvent(ctx, te)
	c.tick(ctx)
}

func TestHandleTelemetryEventOnlyMergesData(t *testing.T) {
	store := &mockStore{}
	c := NewCollector(1, tesla.VehicleID{VIN: "TEST"}, &mockAPI{vehicleState: "online"},
		store, model.CarSettings{UseFleetTelemetry: true}, nil, 0, "", "", nil, slog.Default())

	shift := "D"
	c.handleTelemetryEvent(t.Context(), TelemetryEvent{
		Timestamp: time.Date(2026, 4, 1, 10, 0, 0, 0, time.UTC),
		VehicleData: &tesla.VehicleData{
			DriveState: &tesla.DriveState{ShiftState: &shift, Speed: intPtr(60)},
		},
	})

	if store.drives != 0 {
		t.Fatal("handleTelemetryEvent should NOT start drives")
	}
	if c.state == StateDriving {
		t.Fatal("handleTelemetryEvent should NOT change state")
	}
}

func TestTelemetryTickDriving(t *testing.T) {
	store := &mockStore{}
	c := NewCollector(1, tesla.VehicleID{VIN: "TEST"}, &mockAPI{vehicleState: "online"},
		store, model.CarSettings{UseFleetTelemetry: true}, nil, 0, "", "", nil, slog.Default())
	c.state = StateOnline
	c.stateRec.id = 1

	ctx := t.Context()
	shift := "D"
	lat := 31.23
	lng := 121.47
	feedTelemetry(c, ctx, TelemetryEvent{
		Timestamp: time.Date(2026, 4, 1, 10, 0, 0, 0, time.UTC),
		VehicleData: &tesla.VehicleData{
			DriveState: &tesla.DriveState{Latitude: &lat, Longitude: &lng, ShiftState: &shift, Speed: intPtr(60)},
		},
	})

	if store.drives != 1 {
		t.Fatalf("drives = %d, want 1", store.drives)
	}
	// 2 positions: online snapshot (throttled) + drive start
	if len(store.positions) != 2 {
		t.Fatalf("positions = %d, want 2", len(store.positions))
	}
	if c.state != StateDriving {
		t.Fatalf("state = %v, want Driving", c.state)
	}
}

func TestTelemetryTickCharging(t *testing.T) {
	store := &mockStore{}
	c := NewCollector(1, tesla.VehicleID{VIN: "TEST"}, &mockAPI{vehicleState: "online"},
		store, model.CarSettings{UseFleetTelemetry: true}, nil, 0, "", "", nil, slog.Default())
	c.state = StateOnline
	c.stateRec.id = 1

	ctx := t.Context()
	charging := "Charging"
	lat := 31.23
	lng := 121.47
	feedTelemetry(c, ctx, TelemetryEvent{
		Timestamp: time.Date(2026, 4, 1, 10, 0, 0, 0, time.UTC),
		VehicleData: &tesla.VehicleData{
			DriveState:  &tesla.DriveState{Latitude: &lat, Longitude: &lng},
			ChargeState: &tesla.ChargeState{ChargingState: &charging, ChargerPower: intPtr(7), BatteryLevel: intPtr(50)},
		},
	})

	if store.charges != 1 {
		t.Fatalf("charges = %d, want 1", store.charges)
	}
	if c.state != StateCharging {
		t.Fatalf("state = %v, want Charging", c.state)
	}
}

func TestTelemetryTickDrivingToCharging(t *testing.T) {
	store := &mockStore{}
	c := NewCollector(1, tesla.VehicleID{VIN: "TEST"}, &mockAPI{vehicleState: "online"},
		store, model.CarSettings{UseFleetTelemetry: true}, nil, 0, "", "", nil, slog.Default())
	c.state = StateOnline
	c.stateRec.id = 1

	ctx := t.Context()
	lat := 31.23
	lng := 121.47
	shift := "D"

	// Step 1: Start driving.
	feedTelemetry(c, ctx, TelemetryEvent{
		Timestamp: time.Date(2026, 4, 1, 10, 0, 0, 0, time.UTC),
		VehicleData: &tesla.VehicleData{
			DriveState: &tesla.DriveState{Latitude: &lat, Longitude: &lng, ShiftState: &shift, Speed: intPtr(60)},
		},
	})
	if store.drives != 1 || c.state != StateDriving {
		t.Fatalf("should be driving: drives=%d state=%v", store.drives, c.state)
	}

	// Step 2: Stop driving + start charging. handleDriving detects not driving
	// → endDrive → StateStart. Dirty consumed by handleDriving.
	charging := "Charging"
	park := "P"
	feedTelemetry(c, ctx, TelemetryEvent{
		Timestamp: time.Date(2026, 4, 1, 10, 30, 0, 0, time.UTC),
		VehicleData: &tesla.VehicleData{
			DriveState:  &tesla.DriveState{ShiftState: &park, Speed: intPtr(0)},
			ChargeState: &tesla.ChargeState{ChargingState: &charging, ChargerPower: intPtr(7)},
		},
	})
	if store.closedDrives != 1 {
		t.Fatalf("closedDrives = %d, want 1", store.closedDrives)
	}

	// Step 3: handleStart runs → GetVehicle → online → transitions to Online.
	// Dirty was consumed by handleDriving, but handleStart doesn't consume dirty.
	// Need a new event to trigger handleOnline with charging data.
	feedTelemetry(c, ctx, TelemetryEvent{
		Timestamp: time.Date(2026, 4, 1, 10, 30, 1, 0, time.UTC),
		VehicleData: &tesla.VehicleData{
			ChargeState: &tesla.ChargeState{ChargingState: &charging, ChargerPower: intPtr(7)},
		},
	})

	// After feedTelemetry:
	// - handleTelemetryEvent sets dirty=true
	// - tick() runs. If state is Start: handleStart → GetVehicle("online") → Online.
	//   dirty was NOT consumed by handleStart, still true.
	// - But we only run ONE tick per feedTelemetry, so state is now Online, dirty=true.

	// Step 4: One more tick to process the dirty data in handleOnline.
	c.tick(ctx)

	if store.charges != 1 {
		t.Fatalf("charges = %d, want 1", store.charges)
	}
	if c.state != StateCharging {
		t.Fatalf("state = %v, want Charging", c.state)
	}
}

func TestTelemetryTickChargingStableAcrossPartialEvents(t *testing.T) {
	store := &mockStore{}
	c := NewCollector(1, tesla.VehicleID{VIN: "TEST"}, &mockAPI{vehicleState: "online"},
		store, model.CarSettings{UseFleetTelemetry: true}, nil, 0, "", "", nil, slog.Default())
	c.state = StateOnline
	c.stateRec.id = 1

	ctx := t.Context()
	lat := 31.23
	lng := 121.47
	charging := "Charging"

	feedTelemetry(c, ctx, TelemetryEvent{
		Timestamp: time.Date(2026, 4, 1, 10, 0, 0, 0, time.UTC),
		VehicleData: &tesla.VehicleData{
			DriveState:  &tesla.DriveState{Latitude: &lat, Longitude: &lng},
			ChargeState: &tesla.ChargeState{ChargingState: &charging, ChargerPower: intPtr(7)},
		},
	})
	if store.charges != 1 || c.state != StateCharging {
		t.Fatal("should be charging")
	}

	for i := 0; i < 5; i++ {
		feedTelemetry(c, ctx, TelemetryEvent{
			Timestamp: time.Date(2026, 4, 1, 10, 0, i+1, 0, time.UTC),
			VehicleData: &tesla.VehicleData{
				ClimateState: &tesla.ClimateState{InsideTemp: floatPtr(22.5)},
			},
		})
	}

	if store.closedCharges != 0 {
		t.Fatalf("charging should remain stable: closedCharges=%d", store.closedCharges)
	}
	if store.charges != 1 {
		t.Fatalf("should still have exactly 1 charging process: charges=%d", store.charges)
	}
}

func TestTelemetryTickNoDuplicateWithoutNewData(t *testing.T) {
	store := &mockStore{}
	api := &mockAPI{vehicleState: "online", vehicleData: &tesla.VehicleData{
		Vehicle:    tesla.Vehicle{State: "online"},
		DriveState: &tesla.DriveState{Latitude: ptr(31.23), Longitude: ptr(121.47), ShiftState: ptr("D"), Speed: intPtr(60)},
	}}
	c := NewCollector(1, tesla.VehicleID{VIN: "TEST"}, api,
		store, model.CarSettings{UseFleetTelemetry: true}, nil, 0, "", "", nil, slog.Default())
	c.state = StateOnline
	c.stateRec.id = 1

	ctx := t.Context()
	shift := "D"
	lat := 31.23
	lng := 121.47
	feedTelemetry(c, ctx, TelemetryEvent{
		Timestamp: time.Date(2026, 4, 1, 10, 0, 0, 0, time.UTC),
		VehicleData: &tesla.VehicleData{
			DriveState: &tesla.DriveState{Latitude: &lat, Longitude: &lng, ShiftState: &shift, Speed: intPtr(60)},
		},
	})
	posCount := len(store.positions)

	// Tick without new data — handleDriving falls through to REST fallback,
	// which returns mock driving data. This inserts one REST position.
	c.tick(ctx)
	restPositions := len(store.positions) - posCount

	// Should insert at most 1 position from the REST fallback, not a telemetry duplicate.
	if restPositions > 1 {
		t.Fatalf("REST fallback positions = %d, want <= 1", restPositions)
	}
}

func TestTelemetrySleepDetectsWakeup(t *testing.T) {
	store := &mockStore{}
	c := NewCollector(1, tesla.VehicleID{VIN: "TEST"}, &mockAPI{vehicleState: "asleep"},
		store, model.CarSettings{UseFleetTelemetry: true}, nil, 0, "", "", nil, slog.Default())
	c.state = StateAsleep
	c.stateRec.id = 1

	ctx := t.Context()
	lat := 31.23
	lng := 121.47

	c.handleTelemetryEvent(ctx, TelemetryEvent{
		Timestamp: time.Date(2026, 4, 1, 10, 0, 0, 0, time.UTC),
		VehicleData: &tesla.VehicleData{
			DriveState: &tesla.DriveState{Latitude: &lat, Longitude: &lng},
		},
	})

	// tick: handleSleepOrOffline detects non-empty accumulator → transitions to Online.
	c.tick(ctx)
	if c.state != StateOnline {
		t.Fatalf("state = %v, want Online", c.state)
	}

	// Next tick: handleOnline consumes the accumulated data.
	posCount := len(store.positions)
	c.tick(ctx)
	if len(store.positions) <= posCount {
		t.Fatal("handleOnline should have inserted a position from wakeup data")
	}
}

func TestWatermarkDropsStaleEventsAfterRESTFallback(t *testing.T) {
	api := &mockAPI{vehicleState: "online", vehicleData: &tesla.VehicleData{
		Vehicle:    tesla.Vehicle{State: "online"},
		DriveState: &tesla.DriveState{ShiftState: strPtr("P")},
	}}
	store := &mockStore{}
	c := NewCollector(1, tesla.VehicleID{VIN: "TEST"}, api,
		store, model.CarSettings{UseFleetTelemetry: true}, nil, 0, "", "", nil, slog.Default())
	c.state = StateOnline
	c.stateRec = stateRecord{id: 1, dbState: "online"}

	ctx := t.Context()

	// Simulate normal telemetry
	c.handleTelemetryEvent(ctx, TelemetryEvent{
		Timestamp: time.Now().Add(-2 * time.Minute),
		VehicleData: &tesla.VehicleData{
			DriveState: &tesla.DriveState{ShiftState: strPtr("D"), Speed: intPtr(60)},
		},
	})

	// Force REST fallback by making telemetry stale
	c.lastTelemetryAt = time.Now().Add(-20 * time.Second)
	vd, err := c.fetchData(ctx)
	if err != nil {
		t.Fatalf("fetchData: %v", err)
	}
	if vd.DriveState == nil || vd.DriveState.ShiftState == nil || *vd.DriveState.ShiftState != "P" {
		t.Fatal("expected REST data with ShiftState=P")
	}

	// Simulate stale telemetry events arriving after reconnection
	staleEvent := TelemetryEvent{
		Timestamp: time.Now().Add(-90 * time.Second),
		VehicleData: &tesla.VehicleData{
			DriveState: &tesla.DriveState{ShiftState: strPtr("D"), Speed: intPtr(80)},
		},
	}
	c.handleTelemetryEvent(ctx, staleEvent)

	// Accumulator should still reflect REST data (ShiftState=P), not the stale D
	latest := c.telemetryAcc.Latest()
	if latest.DriveState.ShiftState != nil && *latest.DriveState.ShiftState == "D" {
		t.Fatal("stale telemetry event should have been dropped, but ShiftState was overwritten to D")
	}
}

func TestWatermarkAllowsFreshEventsAfterRESTFallback(t *testing.T) {
	api := &mockAPI{vehicleState: "online", vehicleData: &tesla.VehicleData{
		Vehicle:    tesla.Vehicle{State: "online"},
		DriveState: &tesla.DriveState{ShiftState: strPtr("P")},
	}}
	store := &mockStore{}
	c := NewCollector(1, tesla.VehicleID{VIN: "TEST"}, api,
		store, model.CarSettings{UseFleetTelemetry: true}, nil, 0, "", "", nil, slog.Default())
	c.state = StateOnline
	c.stateRec = stateRecord{id: 1, dbState: "online"}

	ctx := t.Context()

	// Force REST fallback
	c.lastTelemetryAt = time.Now().Add(-20 * time.Second)
	_, err := c.fetchData(ctx)
	if err != nil {
		t.Fatalf("fetchData: %v", err)
	}

	// A fresh event (timestamp in the future relative to watermark) should be merged
	freshEvent := TelemetryEvent{
		Timestamp: time.Now().Add(1 * time.Second),
		VehicleData: &tesla.VehicleData{
			DriveState: &tesla.DriveState{ShiftState: strPtr("D"), Speed: intPtr(60)},
		},
	}
	c.handleTelemetryEvent(ctx, freshEvent)

	latest := c.telemetryAcc.Latest()
	if latest.DriveState.ShiftState == nil || *latest.DriveState.ShiftState != "D" {
		t.Fatal("fresh telemetry event should have been merged")
	}
	if c.lastTelemetryAt.Before(time.Now().Add(-2 * time.Second)) {
		t.Fatal("lastTelemetryAt should have been updated for fresh event")
	}
}

func TestWatermarkAdvancesMonotonically(t *testing.T) {
	store := &mockStore{}
	c := NewCollector(1, tesla.VehicleID{VIN: "TEST"}, &mockAPI{vehicleState: "online"},
		store, model.CarSettings{UseFleetTelemetry: true}, nil, 0, "", "", nil, slog.Default())

	ctx := t.Context()
	t1 := time.Date(2026, 4, 1, 10, 0, 0, 0, time.UTC)
	t2 := time.Date(2026, 4, 1, 10, 0, 1, 0, time.UTC)
	t3 := time.Date(2026, 4, 1, 10, 0, 0, 500000000, time.UTC) // between t1 and t2

	c.handleTelemetryEvent(ctx, TelemetryEvent{
		Timestamp:   t1,
		VehicleData: &tesla.VehicleData{DriveState: &tesla.DriveState{Speed: intPtr(10)}},
	})
	c.handleTelemetryEvent(ctx, TelemetryEvent{
		Timestamp:   t2,
		VehicleData: &tesla.VehicleData{DriveState: &tesla.DriveState{Speed: intPtr(20)}},
	})

	// t3 is between t1 and t2, should be dropped (not after watermark=t2)
	c.handleTelemetryEvent(ctx, TelemetryEvent{
		Timestamp:   t3,
		VehicleData: &tesla.VehicleData{DriveState: &tesla.DriveState{Speed: intPtr(999)}},
	})

	latest := c.telemetryAcc.Latest()
	if latest.DriveState.Speed != nil && *latest.DriveState.Speed == 999 {
		t.Fatal("out-of-order event should have been dropped")
	}
	if c.dataWatermark != t2 {
		t.Fatalf("watermark = %v, want %v", c.dataWatermark, t2)
	}
}

func TestFetchDataRESTFallbackResetsAccumulator(t *testing.T) {
	shift := "D"
	api := &mockAPI{vehicleState: "online", vehicleData: &tesla.VehicleData{
		Vehicle:    tesla.Vehicle{State: "online"},
		DriveState: &tesla.DriveState{ShiftState: strPtr("P")},
	}}
	store := &mockStore{}
	c := NewCollector(1, tesla.VehicleID{VIN: "TEST"}, api,
		store, model.CarSettings{UseFleetTelemetry: true}, nil, 0, "", "", nil, slog.Default())
	c.state = StateOnline

	ctx := t.Context()

	// Pre-populate accumulator with driving data
	c.telemetryAcc = &vehicleAccumulator{}
	c.telemetryAcc.Merge(&tesla.VehicleData{
		DriveState: &tesla.DriveState{ShiftState: &shift, Speed: intPtr(80)},
	})
	c.lastTelemetryAt = time.Now().Add(-20 * time.Second)

	vd, err := c.fetchData(ctx)
	if err != nil {
		t.Fatalf("fetchData: %v", err)
	}

	// Returned data should be from REST (ShiftState=P)
	if *vd.DriveState.ShiftState != "P" {
		t.Fatalf("expected ShiftState=P from REST, got %s", *vd.DriveState.ShiftState)
	}
	// Accumulator should also be reset to REST data
	latest := c.telemetryAcc.Latest()
	if *latest.DriveState.ShiftState != "P" {
		t.Fatalf("accumulator ShiftState = %s, want P", *latest.DriveState.ShiftState)
	}
	// Watermark should be set
	if c.dataWatermark.IsZero() {
		t.Fatal("dataWatermark should be set after REST fallback")
	}
}

func TestReplaceWithRESTPreservesTelemetryOnlyFields(t *testing.T) {
	t.Parallel()
	acc := &vehicleAccumulator{}

	acc.Merge(&tesla.VehicleData{
		ClimateState: &tesla.ClimateState{
			InsideTemp:    floatPtr(22.0),
			ModuleTempMax: floatPtr(35.0),
			ModuleTempMin: floatPtr(28.0),
		},
		ChargeState: &tesla.ChargeState{
			ChargeEnergyUsedAC: floatPtr(12.5),
		},
	})

	rest := &tesla.VehicleData{
		ClimateState: &tesla.ClimateState{
			InsideTemp:  floatPtr(23.0),
			OutsideTemp: floatPtr(30.0),
		},
		ChargeState: &tesla.ChargeState{
			BatteryLevel: intPtr(80),
		},
	}
	result := acc.ReplaceWithREST(rest)

	if result.ClimateState.ModuleTempMax == nil || *result.ClimateState.ModuleTempMax != 35.0 {
		t.Fatalf("ModuleTempMax should be preserved: got %v", result.ClimateState.ModuleTempMax)
	}
	if result.ClimateState.ModuleTempMin == nil || *result.ClimateState.ModuleTempMin != 28.0 {
		t.Fatalf("ModuleTempMin should be preserved: got %v", result.ClimateState.ModuleTempMin)
	}
	if result.ChargeState.ChargeEnergyUsedAC == nil || *result.ChargeState.ChargeEnergyUsedAC != 12.5 {
		t.Fatalf("ChargeEnergyUsedAC should be preserved: got %v", result.ChargeState.ChargeEnergyUsedAC)
	}
	if *result.ClimateState.InsideTemp != 23.0 {
		t.Fatalf("REST InsideTemp should use REST value (23.0), got %v", *result.ClimateState.InsideTemp)
	}
}

func TestReplaceWithRESTFromEmpty(t *testing.T) {
	t.Parallel()
	acc := &vehicleAccumulator{}

	rest := &tesla.VehicleData{
		DriveState: &tesla.DriveState{Speed: intPtr(0)},
	}
	result := acc.ReplaceWithREST(rest)

	if result == nil || result.DriveState == nil {
		t.Fatal("should return REST data even when accumulator was empty")
	}
}

func TestReplaceWithRESTNilClearsAccumulator(t *testing.T) {
	t.Parallel()
	acc := &vehicleAccumulator{}
	acc.Merge(&tesla.VehicleData{
		DriveState: &tesla.DriveState{Speed: intPtr(60)},
	})

	result := acc.ReplaceWithREST(nil)

	if result != nil {
		t.Fatal("ReplaceWithREST(nil) should return nil")
	}
	if !acc.IsEmpty() {
		t.Fatal("accumulator should be empty after ReplaceWithREST(nil)")
	}
}

func TestFetchDataRESTFallbackClearsTelemetryLastTS(t *testing.T) {
	api := &mockAPI{vehicleState: "online", vehicleData: &tesla.VehicleData{
		Vehicle:    tesla.Vehicle{State: "online"},
		DriveState: &tesla.DriveState{ShiftState: strPtr("P")},
	}}
	c := NewCollector(1, tesla.VehicleID{VIN: "TEST"}, api,
		&mockStore{}, model.CarSettings{UseFleetTelemetry: true}, nil, 0, "", "", nil, slog.Default())
	c.state = StateOnline

	c.telemetryAcc = &vehicleAccumulator{}
	c.telemetryAcc.Merge(&tesla.VehicleData{
		DriveState: &tesla.DriveState{Speed: intPtr(60)},
	})
	c.lastTelemetryAt = time.Now().Add(-20 * time.Second)
	c.telemetryLastTS = time.Date(2026, 5, 9, 10, 0, 0, 0, time.UTC)

	_, err := c.fetchData(t.Context())
	if err != nil {
		t.Fatalf("fetchData: %v", err)
	}

	if !c.telemetryLastTS.IsZero() {
		t.Fatalf("telemetryLastTS should be zero after REST fallback, got %v", c.telemetryLastTS)
	}

	ts := c.dataTime()
	if ts.Before(time.Now().Add(-1 * time.Second)) {
		t.Fatal("dataTime() should return ~now after REST fallback, not old telemetry timestamp")
	}
}

func TestFetchDataRESTFallbackPreservesModuleTemp(t *testing.T) {
	api := &mockAPI{vehicleState: "online", vehicleData: &tesla.VehicleData{
		Vehicle: tesla.Vehicle{State: "online"},
		ClimateState: &tesla.ClimateState{
			InsideTemp:  floatPtr(22.0),
			OutsideTemp: floatPtr(30.0),
		},
	}}
	c := NewCollector(1, tesla.VehicleID{VIN: "TEST"}, api,
		&mockStore{}, model.CarSettings{UseFleetTelemetry: true}, nil, 0, "", "", nil, slog.Default())
	c.state = StateDriving

	c.telemetryAcc = &vehicleAccumulator{}
	c.telemetryAcc.Merge(&tesla.VehicleData{
		ClimateState: &tesla.ClimateState{
			ModuleTempMax: floatPtr(35.0),
			ModuleTempMin: floatPtr(28.0),
		},
	})
	c.lastTelemetryAt = time.Now().Add(-20 * time.Second)

	_, err := c.fetchData(t.Context())
	if err != nil {
		t.Fatalf("fetchData: %v", err)
	}

	latest := c.telemetryAcc.Latest()
	if latest.ClimateState.ModuleTempMax == nil || *latest.ClimateState.ModuleTempMax != 35.0 {
		t.Fatalf("ModuleTempMax should be preserved after REST fallback, got %v", latest.ClimateState.ModuleTempMax)
	}
	if latest.ClimateState.ModuleTempMin == nil || *latest.ClimateState.ModuleTempMin != 28.0 {
		t.Fatalf("ModuleTempMin should be preserved after REST fallback, got %v", latest.ClimateState.ModuleTempMin)
	}
	if *latest.ClimateState.InsideTemp != 22.0 {
		t.Fatalf("InsideTemp should be from REST: got %v", *latest.ClimateState.InsideTemp)
	}
}

func strPtr(s string) *string { return &s }

func floatPtr(v float64) *float64 { return &v }
