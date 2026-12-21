package collector

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"os"
	"syscall"
	"testing"
	"time"

	"github.com/skytt/cyberecho/server/internal/model"
	"github.com/skytt/cyberecho/server/internal/tesla"
)

// --- mock API ---

type mockAPI struct {
	vehicleState  string
	vehicleData   *tesla.VehicleData
	getVehicleErr error
	getDataErr    error
	refreshErr    error
	getDataCalls  int // tracks GetVehicleData invocations
	// First N calls return context.DeadlineExceeded (transient), then normal behavior.
	transientDeadlineRefreshAttempts int
	refreshInvocation                int
}

func (m *mockAPI) SetToken(_ string) {}

func (m *mockAPI) RefreshToken(_ context.Context, _ string) (*tesla.AuthToken, error) {
	m.refreshInvocation++
	if m.transientDeadlineRefreshAttempts > 0 && m.refreshInvocation <= m.transientDeadlineRefreshAttempts {
		return nil, context.DeadlineExceeded
	}
	if m.refreshErr != nil {
		return nil, m.refreshErr
	}
	return &tesla.AuthToken{AccessToken: "new", RefreshToken: "new", ExpiresAt: time.Now().Add(time.Hour)}, nil
}

func (m *mockAPI) ListVehicles(_ context.Context) ([]tesla.Vehicle, error) {
	return nil, nil
}

func (m *mockAPI) GetVehicle(_ context.Context, _ tesla.VehicleID) (*tesla.Vehicle, error) {
	if m.getVehicleErr != nil {
		return nil, m.getVehicleErr
	}
	return &tesla.Vehicle{ID: 1, State: m.vehicleState}, nil
}

func (m *mockAPI) GetVehicleData(_ context.Context, _ tesla.VehicleID) (*tesla.VehicleData, error) {
	m.getDataCalls++
	if m.getDataErr != nil {
		return nil, m.getDataErr
	}
	return m.vehicleData, nil
}

func (m *mockAPI) WakeUp(_ context.Context, _ tesla.VehicleID) error {
	return nil
}

func (m *mockAPI) StreamVehicle(_ context.Context, _ tesla.VehicleID, _ chan<- tesla.StreamData) error {
	return nil
}

// --- mock store ---

type mockStore struct {
	positions     []model.Position
	states        []string
	drives        int
	drivesOpen    int
	charges       int
	chargesOpen   int
	closedDrives  int
	closedCharges int

	// Recovery state returned by Open* methods.
	openDriveID   int64
	openChargeID  int64
	openStateID   int64
	openStateName string
	openUpdateID  int64
}

func (s *mockStore) UpsertCar(_ context.Context, car *model.Car) (*model.Car, error) {
	car.ID = 1
	return car, nil
}
func (s *mockStore) GetCarSettings(_ context.Context, _ int64) (*model.CarSettings, error) {
	return &model.CarSettings{SuspendMin: 21, SuspendAfterIdleMin: 15, Enabled: true}, nil
}
func (s *mockStore) InsertPosition(_ context.Context, p *model.Position) (int64, error) {
	s.positions = append(s.positions, *p)
	return int64(len(s.positions)), nil
}
func (s *mockStore) StartState(_ context.Context, _ int64, state string, _ time.Time) (int64, error) {
	s.states = append(s.states, state)
	return int64(len(s.states)), nil
}
func (s *mockStore) CloseState(_ context.Context, _ int64, _ time.Time) error { return nil }
func (s *mockStore) StartDrive(_ context.Context, _ int64, _ time.Time) (int64, error) {
	s.drives++
	s.drivesOpen++
	return int64(s.drives), nil
}
func (s *mockStore) ReopenRecentDrive(_ context.Context, _ int64, _ time.Time, _ time.Duration) (int64, error) {
	return 0, nil
}
func (s *mockStore) CloseDrive(_ context.Context, _ int64) error {
	s.closedDrives++
	s.drivesOpen--
	return nil
}
func (s *mockStore) StartChargingProcess(_ context.Context, _ int64, _ int64, _ time.Time) (int64, error) {
	s.charges++
	s.chargesOpen++
	return int64(s.charges), nil
}
func (s *mockStore) CompleteChargingProcess(_ context.Context, _ int64, _ *float64) error {
	s.closedCharges++
	s.chargesOpen--
	return nil
}
func (s *mockStore) InsertCharge(_ context.Context, _ *model.Charge) (int64, error) { return 1, nil }
func (s *mockStore) StartUpdate(_ context.Context, _ int64, _ time.Time, _ string) (int64, error) {
	return 1, nil
}
func (s *mockStore) FinishUpdate(_ context.Context, _ int64, _ time.Time) error { return nil }
func (s *mockStore) UpdateTeslaCredentialTokens(_ context.Context, _ int64, _, _ []byte, _ time.Time) error {
	return nil
}
func (s *mockStore) OpenDrive(_ context.Context, _ int64) (int64, error) {
	return s.openDriveID, nil
}
func (s *mockStore) OpenChargingProcess(_ context.Context, _ int64) (int64, error) {
	return s.openChargeID, nil
}
func (s *mockStore) OpenState(_ context.Context, _ int64) (int64, string, error) {
	return s.openStateID, s.openStateName, nil
}
func (s *mockStore) OpenUpdate(_ context.Context, _ int64) (int64, error) {
	return s.openUpdateID, nil
}
func (s *mockStore) FindAddressByCoords(_ context.Context, _, _ float64) (int64, error) {
	return 0, nil
}
func (s *mockStore) UpsertAddress(_ context.Context, _ *model.Address) (int64, error) {
	return 1, nil
}
func (s *mockStore) SetDriveAddresses(_ context.Context, _ int64, _, _ *int64) error { return nil }
func (s *mockStore) SetChargingProcessAddress(_ context.Context, _ int64, _ int64) error {
	return nil
}
func (s *mockStore) DrivePositionCoords(_ context.Context, _ int64) (float64, float64, float64, float64, error) {
	return 0, 0, 0, 0, nil
}
func (s *mockStore) ChargingProcessCoords(_ context.Context, _ int64) (float64, float64, error) {
	return 0, 0, nil
}

func newTestCollector(api *mockAPI, store *mockStore) *Collector {
	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError}))
	vid := tesla.VehicleID{ID: 100, DeviceID: 999, VIN: "5YJ3E1EA1PF000000"}
	return NewCollector(1, vid, api, store, model.CarSettings{
		SuspendMin: 21, SuspendAfterIdleMin: 15, Enabled: true,
	}, make([]byte, 32), 1, "refresh", "cn", nil, log)
}

func TestStartToOnline(t *testing.T) {
	api := &mockAPI{vehicleState: "online", vehicleData: &tesla.VehicleData{
		Vehicle: tesla.Vehicle{State: "online"},
		DriveState: &tesla.DriveState{
			Latitude: ptr(31.23), Longitude: ptr(121.47),
		},
	}}
	store := &mockStore{}
	c := newTestCollector(api, store)

	c.tick(context.Background())

	if c.state != StateOnline {
		t.Fatalf("expected StateOnline, got %v", c.state)
	}
	if len(store.states) == 0 || store.states[0] != "online" {
		t.Fatalf("expected online state record, got %v", store.states)
	}
}

func TestStartToAsleep(t *testing.T) {
	api := &mockAPI{vehicleState: "asleep"}
	store := &mockStore{}
	c := newTestCollector(api, store)

	c.tick(context.Background())

	if c.state != StateAsleep {
		t.Fatalf("expected StateAsleep, got %v", c.state)
	}
}

func TestOnlineToDriving(t *testing.T) {
	shift := "D"
	api := &mockAPI{vehicleState: "online", vehicleData: &tesla.VehicleData{
		Vehicle:      tesla.Vehicle{State: "online"},
		DriveState:   &tesla.DriveState{ShiftState: &shift, Latitude: ptr(31.23), Longitude: ptr(121.47)},
		VehicleState: &tesla.VehicleState{Odometer: ptr(10000.0)},
		ChargeState:  &tesla.ChargeState{BatteryLevel: ptr(80)},
	}}
	store := &mockStore{}
	c := newTestCollector(api, store)
	c.state = StateOnline
	c.stateRec.id = 1

	c.tick(context.Background())

	if c.state != StateDriving {
		t.Fatalf("expected StateDriving, got %v", c.state)
	}
	if store.drives != 1 {
		t.Fatalf("expected 1 drive started, got %d", store.drives)
	}
	if len(store.positions) != 2 {
		t.Fatalf("expected 2 positions (online snapshot + drive start), got %d", len(store.positions))
	}
}

func TestDrivingEndToStart(t *testing.T) {
	api := &mockAPI{vehicleData: &tesla.VehicleData{
		Vehicle:      tesla.Vehicle{State: "online"},
		DriveState:   &tesla.DriveState{Latitude: ptr(31.23), Longitude: ptr(121.47)},
		VehicleState: &tesla.VehicleState{Odometer: ptr(10010.0)},
		ChargeState:  &tesla.ChargeState{BatteryLevel: ptr(75)},
	}}
	store := &mockStore{drivesOpen: 1}
	c := newTestCollector(api, store)
	c.state = StateDriving
	c.driveID = 1
	c.stateRec.id = 1

	c.tick(context.Background())

	if c.state != StateStart {
		t.Fatalf("expected StateStart, got %v", c.state)
	}
	if store.closedDrives != 1 {
		t.Fatalf("expected 1 closed drive, got %d", store.closedDrives)
	}
	if len(store.positions) != 1 {
		t.Fatalf("expected 1 final position, got %d", len(store.positions))
	}
}

func TestOnlineToCharging(t *testing.T) {
	charging := "Charging"
	api := &mockAPI{vehicleData: &tesla.VehicleData{
		Vehicle:    tesla.Vehicle{State: "online"},
		DriveState: &tesla.DriveState{Latitude: ptr(31.23), Longitude: ptr(121.47)},
		ChargeState: &tesla.ChargeState{
			ChargingState: &charging, BatteryLevel: ptr(50), ChargerPower: ptr(50),
		},
		VehicleState: &tesla.VehicleState{Odometer: ptr(10000.0)},
	}}
	store := &mockStore{}
	c := newTestCollector(api, store)
	c.state = StateOnline
	c.stateRec.id = 1

	c.tick(context.Background())

	if c.state != StateCharging {
		t.Fatalf("expected StateCharging, got %v", c.state)
	}
	if store.charges != 1 {
		t.Fatalf("expected 1 charging process started, got %d", store.charges)
	}
}

func TestChargingCompleteToStart(t *testing.T) {
	stopped := "Complete"
	api := &mockAPI{vehicleData: &tesla.VehicleData{
		Vehicle:     tesla.Vehicle{State: "online"},
		DriveState:  &tesla.DriveState{Latitude: ptr(31.23), Longitude: ptr(121.47)},
		ChargeState: &tesla.ChargeState{ChargingState: &stopped, BatteryLevel: ptr(90)},
	}}
	store := &mockStore{chargesOpen: 1}
	c := newTestCollector(api, store)
	c.state = StateCharging
	c.chargeID = 1
	c.stateRec.id = 1

	c.tick(context.Background())

	if c.state != StateStart {
		t.Fatalf("expected StateStart, got %v", c.state)
	}
	if store.closedCharges != 1 {
		t.Fatalf("expected 1 completed charge, got %d", store.closedCharges)
	}
	if len(store.positions) != 1 {
		t.Fatalf("expected 1 final position, got %d", len(store.positions))
	}
}

func TestAsleepStaysAsleep(t *testing.T) {
	api := &mockAPI{vehicleState: "asleep"}
	store := &mockStore{}
	c := newTestCollector(api, store)
	c.state = StateAsleep
	c.stateRec.id = 1

	c.tick(context.Background())

	if c.state != StateAsleep {
		t.Fatalf("expected StateAsleep, got %v", c.state)
	}
}

func TestAsleepToOnline(t *testing.T) {
	api := &mockAPI{vehicleState: "online", vehicleData: &tesla.VehicleData{
		Vehicle:    tesla.Vehicle{State: "online"},
		DriveState: &tesla.DriveState{Latitude: ptr(31.23), Longitude: ptr(121.47)},
	}}
	store := &mockStore{}
	c := newTestCollector(api, store)
	c.state = StateAsleep
	c.stateRec.id = 1

	c.tick(context.Background())

	if c.state != StateOnline {
		t.Fatalf("expected StateOnline, got %v", c.state)
	}
}

func TestSuspendedStaysWhenOnline(t *testing.T) {
	api := &mockAPI{vehicleState: "online"}
	store := &mockStore{}
	c := newTestCollector(api, store)
	c.state = StateSuspended
	c.stateRec.id = 1

	c.tick(context.Background())

	if c.state != StateSuspended {
		t.Fatalf("expected StateSuspended, got %v", c.state)
	}
}

func TestSuspendedToAsleep(t *testing.T) {
	api := &mockAPI{vehicleState: "asleep"}
	store := &mockStore{}
	c := newTestCollector(api, store)
	c.state = StateSuspended
	c.stateRec.id = 1

	c.tick(context.Background())

	if c.state != StateAsleep {
		t.Fatalf("expected StateAsleep, got %v", c.state)
	}
}

func TestDriveTimeoutAt15Min(t *testing.T) {
	api := &mockAPI{getDataErr: tesla.ErrVehicleUnavailable}
	store := &mockStore{drivesOpen: 1}
	c := newTestCollector(api, store)
	c.state = StateDriving
	c.driveID = 1
	c.stateRec.id = 1

	// First tick: starts unavailable tracking
	c.tick(context.Background())
	if c.state != StateDriving {
		t.Fatalf("expected StateDriving after first timeout tick, got %v", c.state)
	}

	// Simulate 14 minutes elapsed — should still be driving
	c.unavailableSince = time.Now().Add(-14 * time.Minute)
	c.tick(context.Background())
	if c.state != StateDriving {
		t.Fatalf("expected StateDriving at 14min, got %v", c.state)
	}

	// Simulate 16 minutes elapsed — should timeout
	c.unavailableSince = time.Now().Add(-16 * time.Minute)
	c.tick(context.Background())
	if c.state != StateStart {
		t.Fatalf("expected StateStart after timeout, got %v", c.state)
	}
	if store.closedDrives != 1 {
		t.Fatalf("expected drive closed on timeout, got %d", store.closedDrives)
	}
}

func TestMidDriveChargingDetection(t *testing.T) {
	rangeBeforeKm := 200.0
	rangeAfterKm := 210.0
	rangeAfter := rangeAfterKm / 1.60934

	api := &mockAPI{getDataErr: tesla.ErrVehicleUnavailable}
	store := &mockStore{drivesOpen: 1}
	c := newTestCollector(api, store)
	c.state = StateDriving
	c.driveID = 1
	c.stateRec.id = 1
	c.lastIdealRange = &rangeBeforeKm

	// Go unavailable
	c.tick(context.Background())
	c.unavailableSince = time.Now().Add(-6 * time.Minute)

	// Come back online with higher range → should detect charging
	charging := "Charging"
	api.getDataErr = nil
	api.vehicleData = &tesla.VehicleData{
		Vehicle:    tesla.Vehicle{State: "online"},
		DriveState: &tesla.DriveState{Latitude: ptr(31.23), Longitude: ptr(121.47)},
		ChargeState: &tesla.ChargeState{
			IdealBatteryRange: &rangeAfter,
			ChargingState:     &charging,
			BatteryLevel:      ptr(85),
			ChargerPower:      ptr(50),
		},
		VehicleState: &tesla.VehicleState{Odometer: ptr(10000.0)},
	}

	c.tick(context.Background())

	if c.state != StateCharging {
		t.Fatalf("expected StateCharging after mid-drive charge detect, got %v", c.state)
	}
	if store.closedDrives != 1 {
		t.Fatalf("expected drive closed, got %d closed", store.closedDrives)
	}
	if store.charges != 1 {
		t.Fatalf("expected charging process started, got %d", store.charges)
	}
}

func TestOnlinePositionThrottling(t *testing.T) {
	api := &mockAPI{vehicleData: &tesla.VehicleData{
		Vehicle:    tesla.Vehicle{State: "online"},
		DriveState: &tesla.DriveState{Latitude: ptr(31.23), Longitude: ptr(121.47)},
		VehicleState: &tesla.VehicleState{
			IsUserPresent: ptr(false),
			Locked:        ptr(true),
		},
		ChargeState: &tesla.ChargeState{BatteryLevel: ptr(80)},
	}}
	store := &mockStore{}
	c := newTestCollector(api, store)
	c.state = StateOnline
	c.stateRec.id = 1

	// First tick: lastPositionAt is zero → writes position
	c.tick(context.Background())
	if len(store.positions) != 1 {
		t.Fatalf("expected 1 position after first tick, got %d", len(store.positions))
	}

	// Second tick: within 5min → no new position
	c.tick(context.Background())
	if len(store.positions) != 1 {
		t.Fatalf("expected still 1 position after second tick, got %d", len(store.positions))
	}

	// Simulate 6 minutes passed
	c.lastPositionAt = time.Now().Add(-6 * time.Minute)
	c.tick(context.Background())
	if len(store.positions) != 2 {
		t.Fatalf("expected 2 positions after 6min gap, got %d", len(store.positions))
	}
}

func TestChargingIntervalDynamic(t *testing.T) {
	tests := []struct {
		power   int
		wantSec int
	}{
		{0, 5},
		{7, 20},  // 250/7 = 35 → capped at 20
		{50, 5},  // 250/50 = 5
		{100, 5}, // 250/100 = 2 → capped at 5
		{25, 10}, // 250/25 = 10
	}
	for _, tt := range tests {
		got := chargingInterval(tt.power)
		want := time.Duration(tt.wantSec) * time.Second
		if got != want {
			t.Errorf("chargingInterval(%d) = %v, want %v", tt.power, got, want)
		}
	}
}

func TestCanFallAsleep(t *testing.T) {
	tests := []struct {
		name   string
		vd     *tesla.VehicleData
		expect bool
	}{
		{
			name:   "idle vehicle",
			vd:     &tesla.VehicleData{},
			expect: true,
		},
		{
			name:   "user present",
			vd:     &tesla.VehicleData{VehicleState: &tesla.VehicleState{IsUserPresent: ptr(true)}},
			expect: false,
		},
		{
			name:   "sentry on",
			vd:     &tesla.VehicleData{VehicleState: &tesla.VehicleState{SentryMode: ptr(true)}},
			expect: false,
		},
		{
			name:   "door open",
			vd:     &tesla.VehicleData{VehicleState: &tesla.VehicleState{DF: ptr(1)}},
			expect: false,
		},
		{
			name:   "preconditioning",
			vd:     &tesla.VehicleData{ClimateState: &tesla.ClimateState{IsPreconditioning: ptr(true)}},
			expect: false,
		},
		{
			name:   "dog mode",
			vd:     &tesla.VehicleData{ClimateState: &tesla.ClimateState{ClimateKeeperMode: ptr("dog")}},
			expect: false,
		},
		{
			name:   "power draw",
			vd:     &tesla.VehicleData{DriveState: &tesla.DriveState{Power: ptr(5)}},
			expect: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := CanFallAsleep(tt.vd, false)
			if got != tt.expect {
				t.Fatalf("CanFallAsleep = %v, want %v", got, tt.expect)
			}
		})
	}
}

// --- streaming tests ---

func TestSuspendedStreamDrivingDetected(t *testing.T) {
	store := &mockStore{}
	c := newTestCollector(&mockAPI{vehicleState: "online"}, store)
	c.state = StateSuspended
	c.stateRec.id = 1

	ch := make(chan tesla.StreamData, 1)
	c.streamCh = ch
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	c.streamCancel = cancel

	shift := "D"
	c.handleSuspendedStream(ctx, tesla.StreamData{ShiftState: &shift})

	if c.state != StateStart {
		t.Fatalf("expected StateStart, got %v", c.state)
	}
	if c.streamCh != nil {
		t.Fatal("expected streaming stopped")
	}
}

func TestSuspendedStreamPowerDetected(t *testing.T) {
	store := &mockStore{}
	c := newTestCollector(&mockAPI{vehicleState: "online"}, store)
	c.state = StateSuspended
	c.stateRec.id = 1

	ch := make(chan tesla.StreamData, 1)
	c.streamCh = ch
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	c.streamCancel = cancel

	power := -5
	c.handleSuspendedStream(ctx, tesla.StreamData{Power: &power})

	if c.state != StateStart {
		t.Fatalf("expected StateStart, got %v", c.state)
	}
	if c.streamCh != nil {
		t.Fatal("expected streaming stopped")
	}
}

func TestSuspendedStreamIdleIgnored(t *testing.T) {
	c := newTestCollector(&mockAPI{vehicleState: "online"}, &mockStore{})
	c.state = StateSuspended
	c.stateRec.id = 1

	zeroPower := 0
	c.handleSuspendedStream(context.Background(), tesla.StreamData{Power: &zeroPower})

	if c.state != StateSuspended {
		t.Fatalf("expected StateSuspended, got %v", c.state)
	}
}

func TestStreamEventDispatch(t *testing.T) {
	store := &mockStore{drivesOpen: 1}
	c := newTestCollector(&mockAPI{}, store)
	c.state = StateDriving
	c.driveID = 1

	shift := "D"
	sd := tesla.StreamData{
		ShiftState: &shift,
		EstLat:     ptr(31.23),
		EstLng:     ptr(121.47),
		Time:       time.Now(),
	}
	c.handleStreamEvent(context.Background(), sd)

	if len(store.positions) != 1 {
		t.Fatalf("expected 1 position from stream, got %d", len(store.positions))
	}
}

func TestStreamEventIgnoredInOtherStates(t *testing.T) {
	store := &mockStore{}
	c := newTestCollector(&mockAPI{}, store)

	for _, s := range []State{StateStart, StateOnline, StateCharging, StateUpdating, StateAsleep, StateOffline} {
		c.state = s
		shift := "D"
		c.handleStreamEvent(context.Background(), tesla.StreamData{ShiftState: &shift})
	}

	if len(store.positions) != 0 {
		t.Fatalf("expected no positions from non-driving/suspended states, got %d", len(store.positions))
	}
}

func TestDrivingStreamStopsOnPark(t *testing.T) {
	store := &mockStore{drivesOpen: 1}
	c := newTestCollector(&mockAPI{}, store)
	c.state = StateDriving
	c.driveID = 1

	ch := make(chan tesla.StreamData, 1)
	c.streamCh = ch
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	c.streamCancel = cancel

	park := "P"
	c.handleStreamData(ctx, tesla.StreamData{ShiftState: &park})

	if c.streamCh != nil {
		t.Fatal("expected streaming stopped on P shift")
	}
}

// --- error handling tests ---

func TestOnlineVehicleUnavailableToStart(t *testing.T) {
	api := &mockAPI{getDataErr: tesla.ErrVehicleUnavailable}
	store := &mockStore{}
	c := newTestCollector(api, store)
	c.state = StateOnline
	c.stateRec.id = 1

	c.tick(context.Background())

	if c.state != StateStart {
		t.Fatalf("expected StateStart, got %v", c.state)
	}
}

func TestUpdatingVehicleUnavailableStays(t *testing.T) {
	api := &mockAPI{getDataErr: tesla.ErrVehicleUnavailable, vehicleState: "online"}
	store := &mockStore{}
	c := newTestCollector(api, store)
	c.state = StateUpdating
	c.updateID = 1
	c.stateRec.id = 1

	c.tick(context.Background())

	if c.state != StateUpdating {
		t.Fatalf("expected StateUpdating, got %v", c.state)
	}
}

func TestUpdatingVehicleAsleepFinishes(t *testing.T) {
	api := &mockAPI{getDataErr: tesla.ErrVehicleUnavailable, vehicleState: "asleep"}
	store := &mockStore{}
	c := newTestCollector(api, store)
	c.state = StateUpdating
	c.updateID = 1
	c.stateRec.id = 1

	c.tick(context.Background())

	if c.state != StateStart {
		t.Fatalf("expected StateStart after asleep detection, got %v", c.state)
	}
	if c.updateID != 0 {
		t.Fatal("expected updateID reset to 0")
	}
}

func TestUpdatingBypassesAccumulator(t *testing.T) {
	api := &mockAPI{vehicleData: &tesla.VehicleData{
		Vehicle:      tesla.Vehicle{State: "online"},
		VehicleState: &tesla.VehicleState{},
	}}
	store := &mockStore{}
	c := newTestCollector(api, store)
	c.state = StateUpdating
	c.updateID = 1
	c.stateRec.id = 1
	c.settings.UseFleetTelemetry = true
	c.telemetryAcc = &vehicleAccumulator{}
	// Seed the accumulator with stale "installing" data
	c.telemetryAcc.Merge(&tesla.VehicleData{
		VehicleState: &tesla.VehicleState{
			SoftwareUpdate: &tesla.SoftwareUpdate{Status: "installing"},
		},
	})
	c.lastTelemetryAt = time.Now()

	c.tick(context.Background())

	if c.state != StateOnline {
		t.Fatalf("expected StateOnline (REST bypasses stale accumulator), got %v", c.state)
	}
	if api.getDataCalls != 1 {
		t.Fatalf("expected 1 REST call, got %d", api.getDataCalls)
	}
}

func TestChargingVehicleUnavailableStays(t *testing.T) {
	api := &mockAPI{getDataErr: tesla.ErrVehicleOffline}
	store := &mockStore{chargesOpen: 1}
	c := newTestCollector(api, store)
	c.state = StateCharging
	c.chargeID = 1
	c.stateRec.id = 1

	c.tick(context.Background())

	if c.state != StateCharging {
		t.Fatalf("expected StateCharging, got %v", c.state)
	}
}

// --- Run loop test ---

func TestRunLoopStreamWakesImmediately(t *testing.T) {
	api := &mockAPI{vehicleState: "online", vehicleData: &tesla.VehicleData{
		Vehicle:    tesla.Vehicle{State: "online"},
		DriveState: &tesla.DriveState{Latitude: ptr(31.23), Longitude: ptr(121.47)},
	}}
	store := &mockStore{}
	c := newTestCollector(api, store)
	c.state = StateSuspended
	c.stateRec.id = 1

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	ch := make(chan tesla.StreamData, 1)
	c.streamCh = ch
	_, streamCancel := context.WithCancel(ctx)
	c.streamCancel = streamCancel

	done := make(chan struct{})
	go func() {
		defer close(done)
		c.Run(ctx)
	}()
	time.Sleep(50 * time.Millisecond)

	shift := "D"
	ch <- tesla.StreamData{ShiftState: &shift}
	time.Sleep(50 * time.Millisecond)

	cancel()
	streamCancel()
	<-done

	if c.state != StateStart {
		t.Fatalf("expected StateStart from stream wakeup, got %v", c.state)
	}
}

// --- handleAPIError tests ---

func TestHandleAPIError401RefreshSuccess(t *testing.T) {
	api := &mockAPI{getDataErr: tesla.ErrUnauthorized}
	store := &mockStore{}
	c := newTestCollector(api, store)
	c.state = StateOnline
	c.stateRec.id = 1

	handled := c.handleAPIError(context.Background(), tesla.ErrUnauthorized)
	if !handled {
		t.Fatal("expected error to be handled")
	}
	if c.refresh != "new" {
		t.Fatalf("expected refreshed token, got %q", c.refresh)
	}
}

func TestHandleAPIError401RefreshFails(t *testing.T) {
	api := &mockAPI{refreshErr: errors.New("refresh failed")}
	store := &mockStore{}
	c := newTestCollector(api, store)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	c.cancel = cancel

	handled := c.handleAPIError(ctx, tesla.ErrUnauthorized)
	if !handled {
		t.Fatal("expected error to be handled")
	}
	if ctx.Err() == nil {
		t.Fatal("expected collector stopped after refresh failure")
	}
}

func TestHandleAPIErrorTokenExpired(t *testing.T) {
	api := &mockAPI{}
	store := &mockStore{}
	c := newTestCollector(api, store)

	handled := c.handleAPIError(context.Background(), tesla.ErrTokenExpired)
	if !handled {
		t.Fatal("expected ErrTokenExpired to be handled")
	}
	if c.refresh != "new" {
		t.Fatalf("expected refreshed token, got %q", c.refresh)
	}
}

func TestIsTransientRefreshNetworkError(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		err  error
		want bool
	}{
		{"nil", nil, false},
		{"canceled", context.Canceled, false},
		{"deadline", context.DeadlineExceeded, true},
		{"wrapped deadline", fmt.Errorf("post: %w", context.DeadlineExceeded), true},
		{"opaque", errors.New("refresh failed"), false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := isTransientRefreshNetworkError(tc.err); got != tc.want {
				t.Fatalf("got %v want %v", got, tc.want)
			}
		})
	}
	if !isTransientRefreshNetworkError(&net.OpError{Err: syscall.ECONNRESET}) {
		t.Fatal("expected ECONNRESET op error to be transient")
	}
	timeoutErr := &timeoutNetError{}
	if !isTransientRefreshNetworkError(timeoutErr) {
		t.Fatal("expected net.Error with Timeout true")
	}
}

type timeoutNetError struct{}

func (timeoutNetError) Error() string   { return "timeout" }
func (timeoutNetError) Timeout() bool   { return true }
func (timeoutNetError) Temporary() bool { return true }

func TestRefreshTokensSucceedsAfterTransientFailures(t *testing.T) {
	old := refreshTokenBackoffBase
	refreshTokenBackoffBase = 5 * time.Millisecond
	defer func() { refreshTokenBackoffBase = old }()

	api := &mockAPI{transientDeadlineRefreshAttempts: 2}
	store := &mockStore{}
	c := newTestCollector(api, store)

	err := c.refreshTokens(context.Background())
	if err != nil {
		t.Fatalf("refreshTokens: %v", err)
	}
	if api.refreshInvocation != 3 {
		t.Fatalf("expected 3 RefreshToken calls, got %d", api.refreshInvocation)
	}
	if c.refresh != "new" {
		t.Fatalf("expected refreshed refresh token, got %q", c.refresh)
	}
}

func TestRefreshTokensStopsAfterExhaustingTransientRetries(t *testing.T) {
	old := refreshTokenBackoffBase
	refreshTokenBackoffBase = time.Millisecond
	defer func() { refreshTokenBackoffBase = old }()

	api := &mockAPI{transientDeadlineRefreshAttempts: refreshTokenMaxAttempts}
	store := &mockStore{}
	c := newTestCollector(api, store)

	err := c.refreshTokens(context.Background())
	if err == nil || !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected final DeadlineExceeded, got %v", err)
	}
	if api.refreshInvocation != refreshTokenMaxAttempts {
		t.Fatalf("expected %d RefreshToken calls, got %d", refreshTokenMaxAttempts, api.refreshInvocation)
	}
}

func TestHandleAPIErrorVehicleNotFound(t *testing.T) {
	api := &mockAPI{}
	store := &mockStore{}
	c := newTestCollector(api, store)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	c.cancel = cancel

	handled := c.handleAPIError(ctx, tesla.ErrVehicleNotFound)
	if !handled {
		t.Fatal("expected error to be handled")
	}
	if ctx.Err() == nil {
		t.Fatal("expected collector stopped on vehicle not found")
	}
}

func TestHandleAPIError429RateLimit(t *testing.T) {
	api := &mockAPI{}
	store := &mockStore{}
	c := newTestCollector(api, store)

	rlErr := &tesla.RateLimitedError{RetryAfter: time.Millisecond}
	start := time.Now()
	handled := c.handleAPIError(context.Background(), rlErr)
	elapsed := time.Since(start)

	if !handled {
		t.Fatal("expected rate limit to be handled")
	}
	if elapsed < time.Millisecond {
		t.Fatal("expected sleep for RetryAfter duration")
	}
}

func TestHandleAPIErrorUnknownNotHandled(t *testing.T) {
	c := newTestCollector(&mockAPI{}, &mockStore{})
	handled := c.handleAPIError(context.Background(), errors.New("something random"))
	if handled {
		t.Fatal("expected unknown error not to be handled")
	}
}

// --- tryToSuspend tests ---

func TestTryToSuspendNotIdle(t *testing.T) {
	c := newTestCollector(&mockAPI{}, &mockStore{})
	c.state = StateOnline
	c.stateRec.id = 1
	c.lastUsed = time.Now()

	vd := &tesla.VehicleData{
		VehicleState: &tesla.VehicleState{IsUserPresent: ptr(true)},
	}
	c.tryToSuspend(context.Background(), vd)

	if c.state != StateOnline {
		t.Fatalf("expected StateOnline (no suspend), got %v", c.state)
	}
}

func TestTryToSuspendNotEnoughIdleTime(t *testing.T) {
	c := newTestCollector(&mockAPI{}, &mockStore{})
	c.state = StateOnline
	c.stateRec.id = 1
	c.lastUsed = time.Now().Add(-5 * time.Minute)

	vd := &tesla.VehicleData{}
	c.tryToSuspend(context.Background(), vd)

	if c.state != StateOnline {
		t.Fatalf("expected StateOnline (idle too short), got %v", c.state)
	}
}

func TestTryToSuspendSuccess(t *testing.T) {
	store := &mockStore{}
	c := newTestCollector(&mockAPI{}, store)
	c.state = StateOnline
	c.stateRec.id = 1
	c.lastUsed = time.Now().Add(-20 * time.Minute)

	vd := &tesla.VehicleData{}
	c.tryToSuspend(context.Background(), vd)

	if c.state != StateSuspended {
		t.Fatalf("expected StateSuspended, got %v", c.state)
	}
}

func TestTryToSuspendWithStreaming(t *testing.T) {
	store := &mockStore{}
	api := &mockAPI{}
	c := newTestCollector(api, store)
	c.state = StateOnline
	c.stateRec.id = 1
	c.settings.UseStreamingAPI = true
	c.lastUsed = time.Now().Add(-20 * time.Minute)

	vd := &tesla.VehicleData{}
	c.tryToSuspend(context.Background(), vd)

	if c.state != StateSuspended {
		t.Fatalf("expected StateSuspended, got %v", c.state)
	}
	if c.streamCh == nil {
		t.Fatal("expected streaming started on suspend")
	}
}

func TestTryToSuspendSentryBlocksSleep(t *testing.T) {
	c := newTestCollector(&mockAPI{}, &mockStore{})
	c.state = StateOnline
	c.stateRec.id = 1
	c.lastUsed = time.Now().Add(-20 * time.Minute)

	vd := &tesla.VehicleData{
		VehicleState: &tesla.VehicleState{SentryMode: ptr(true)},
	}
	c.tryToSuspend(context.Background(), vd)

	if c.state != StateOnline {
		t.Fatalf("expected StateOnline (sentry blocks sleep), got %v", c.state)
	}
}

func TestHandleOnlineIdleSuspendsAfterThreshold(t *testing.T) {
	api := &mockAPI{vehicleState: "online", vehicleData: &tesla.VehicleData{
		Vehicle: tesla.Vehicle{State: "online"},
		DriveState: &tesla.DriveState{
			Latitude: ptr(31.23), Longitude: ptr(121.47),
		},
	}}
	store := &mockStore{}
	c := newTestCollector(api, store)
	c.state = StateOnline
	c.stateRec = stateRecord{id: 1, dbState: "online"}

	// Simulate many ticks while idle: handleOnline should NOT reset lastUsed
	// on each tick, allowing idle time to accumulate.
	c.lastUsed = time.Now().Add(-20 * time.Minute)
	for i := 0; i < 5; i++ {
		c.tick(context.Background())
		if c.state != StateOnline && c.state != StateSuspended {
			t.Fatalf("tick %d: unexpected state %v", i, c.state)
		}
		if c.state == StateSuspended {
			return
		}
	}
	t.Fatal("expected StateSuspended after idle ticks, still Online")
}

// --- handleUpdating tests ---

func TestUpdatingStillUpdating(t *testing.T) {
	api := &mockAPI{vehicleData: &tesla.VehicleData{
		Vehicle: tesla.Vehicle{State: "online"},
		VehicleState: &tesla.VehicleState{
			SoftwareUpdate: &tesla.SoftwareUpdate{Status: "installing"},
		},
	}}
	store := &mockStore{}
	c := newTestCollector(api, store)
	c.state = StateUpdating
	c.updateID = 1
	c.stateRec.id = 1

	c.tick(context.Background())

	if c.state != StateUpdating {
		t.Fatalf("expected StateUpdating, got %v", c.state)
	}
}

func TestUpdatingCompleteToOnline(t *testing.T) {
	api := &mockAPI{vehicleData: &tesla.VehicleData{
		Vehicle:      tesla.Vehicle{State: "online"},
		VehicleState: &tesla.VehicleState{},
	}}
	store := &mockStore{}
	c := newTestCollector(api, store)
	c.state = StateUpdating
	c.updateID = 1
	c.stateRec.id = 1

	c.tick(context.Background())

	if c.state != StateOnline {
		t.Fatalf("expected StateOnline after update, got %v", c.state)
	}
	if c.updateID != 0 {
		t.Fatal("expected updateID reset to 0")
	}
}

// --- state recovery tests ---

func TestRestoreOpenDrive(t *testing.T) {
	store := &mockStore{openDriveID: 42, openStateID: 5, openStateName: "online"}
	c := newTestCollector(&mockAPI{vehicleState: "online"}, store)

	c.restoreState(context.Background())

	if c.state != StateDriving {
		t.Fatalf("expected StateDriving, got %v", c.state)
	}
	if c.driveID != 42 {
		t.Fatalf("expected driveID=42, got %d", c.driveID)
	}
	if c.stateRec.id != 5 {
		t.Fatalf("expected stateRec.id=5, got %d", c.stateRec.id)
	}
}

func TestRestoreOpenCharge(t *testing.T) {
	store := &mockStore{openChargeID: 15, openStateID: 3, openStateName: "online"}
	c := newTestCollector(&mockAPI{}, store)

	c.restoreState(context.Background())

	if c.state != StateCharging {
		t.Fatalf("expected StateCharging, got %v", c.state)
	}
	if c.chargeID != 15 {
		t.Fatalf("expected chargeID=15, got %d", c.chargeID)
	}
}

func TestRestoreOpenUpdate(t *testing.T) {
	store := &mockStore{openUpdateID: 7, openStateID: 2, openStateName: "online"}
	c := newTestCollector(&mockAPI{}, store)

	c.restoreState(context.Background())

	if c.state != StateUpdating {
		t.Fatalf("expected StateUpdating, got %v", c.state)
	}
	if c.updateID != 7 {
		t.Fatalf("expected updateID=7, got %d", c.updateID)
	}
}

func TestRestoreStateOnly(t *testing.T) {
	tests := []struct {
		name      string
		dbState   string
		wantState State
	}{
		{"online", "online", StateOnline},
		{"asleep", "asleep", StateAsleep},
		{"offline", "offline", StateOffline},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := &mockStore{openStateID: 1, openStateName: tt.dbState}
			c := newTestCollector(&mockAPI{}, store)
			c.restoreState(context.Background())
			if c.state != tt.wantState {
				t.Fatalf("expected %v, got %v", tt.wantState, c.state)
			}
		})
	}
}

func TestRestoreNothingStaysStart(t *testing.T) {
	store := &mockStore{}
	c := newTestCollector(&mockAPI{}, store)

	c.restoreState(context.Background())

	if c.state != StateStart {
		t.Fatalf("expected StateStart, got %v", c.state)
	}
}

func TestRestoreDriveTakesPriorityOverCharge(t *testing.T) {
	store := &mockStore{openDriveID: 10, openChargeID: 20}
	c := newTestCollector(&mockAPI{}, store)

	c.restoreState(context.Background())

	if c.state != StateDriving {
		t.Fatalf("expected StateDriving (drive priority), got %v", c.state)
	}
	if c.driveID != 10 {
		t.Fatalf("expected driveID=10, got %d", c.driveID)
	}
	if c.chargeID != 20 {
		t.Fatalf("expected chargeID=20 (still restored), got %d", c.chargeID)
	}
}

func TestRestoreResumeThenDriveEnds(t *testing.T) {
	store := &mockStore{openDriveID: 42, openStateID: 5, openStateName: "online"}
	api := &mockAPI{vehicleData: &tesla.VehicleData{
		Vehicle:      tesla.Vehicle{State: "online"},
		DriveState:   &tesla.DriveState{Latitude: ptr(31.23), Longitude: ptr(121.47)},
		VehicleState: &tesla.VehicleState{Odometer: ptr(10010.0)},
		ChargeState:  &tesla.ChargeState{BatteryLevel: ptr(75)},
	}}
	c := newTestCollector(api, store)

	c.restoreState(context.Background())
	if c.state != StateDriving || c.driveID != 42 {
		t.Fatalf("expected StateDriving/42, got %v/%d", c.state, c.driveID)
	}

	c.tick(context.Background())

	if c.state != StateStart {
		t.Fatalf("expected StateStart after drive end, got %v", c.state)
	}
	if store.closedDrives != 1 {
		t.Fatalf("expected original drive closed, got %d", store.closedDrives)
	}
	if c.driveID != 0 {
		t.Fatalf("expected driveID=0, got %d", c.driveID)
	}
}

func TestCleanupDoesNotCloseRecords(t *testing.T) {
	store := &mockStore{}
	c := newTestCollector(&mockAPI{}, store)
	c.stateRec.id = 1
	c.driveID = 42
	c.chargeID = 15

	c.cleanup(context.Background())

	if store.closedDrives != 0 {
		t.Fatal("cleanup should not close drives")
	}
	if store.closedCharges != 0 {
		t.Fatal("cleanup should not close charges")
	}
	if c.driveID != 42 {
		t.Fatal("cleanup should not touch driveID")
	}
}

func TestIdentifyModel(t *testing.T) {
	tests := []struct {
		carType   string
		wantModel string
		wantEff   float64
	}{
		{"model3", "3", 0.153},
		{"modely", "Y", 0.153},
		{"modelx", "X", 0.226},
		{"models2", "S", 0.189},
		{"lychee", "S", 0.189},
		{"tamarind", "X", 0.226},
		{"unknown", "?", 0.153},
	}

	for _, tt := range tests {
		m, e := IdentifyModel(tt.carType)
		if m != tt.wantModel || e != tt.wantEff {
			t.Errorf("IdentifyModel(%q) = (%q, %v), want (%q, %v)",
				tt.carType, m, e, tt.wantModel, tt.wantEff)
		}
	}
}

// --- fetchData / interval / transitionTo refactoring tests ---

func newTelemetryCollector(api *mockAPI, store *mockStore) *Collector {
	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelError}))
	vid := tesla.VehicleID{ID: 100, DeviceID: 999, VIN: "5YJ3E1EA1PF000000"}
	return NewCollector(1, vid, api, store, model.CarSettings{
		SuspendMin: 21, SuspendAfterIdleMin: 15, Enabled: true,
		UseFleetTelemetry: true,
	}, make([]byte, 32), 1, "refresh", "cn", nil, log)
}

func TestFetchDataTelemetryFreshUsesAccumulator(t *testing.T) {
	api := &mockAPI{vehicleData: &tesla.VehicleData{
		Vehicle: tesla.Vehicle{State: "online"},
	}}
	c := newTelemetryCollector(api, &mockStore{})
	c.telemetryAcc.Merge(&tesla.VehicleData{
		Vehicle: tesla.Vehicle{State: "online"},
	})
	c.lastTelemetryAt = time.Now()

	before := api.getDataCalls
	vd, err := c.fetchData(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if vd == nil {
		t.Fatal("expected non-nil vehicle data from accumulator")
	}
	if api.getDataCalls != before {
		t.Fatal("expected no REST call when telemetry is fresh")
	}
}

func TestFetchDataTelemetryStaleCallsREST(t *testing.T) {
	api := &mockAPI{vehicleData: &tesla.VehicleData{
		Vehicle: tesla.Vehicle{State: "online"},
	}}
	c := newTelemetryCollector(api, &mockStore{})
	c.state = StateOnline
	c.telemetryAcc.Merge(&tesla.VehicleData{
		Vehicle: tesla.Vehicle{State: "online"},
	})
	// Older than intervalFor(StateOnline) = 15s, so fetchData should use REST.
	c.lastTelemetryAt = time.Now().Add(-20 * time.Second)

	before := api.getDataCalls
	vd, err := c.fetchData(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if vd == nil {
		t.Fatal("expected non-nil vehicle data from REST fallback")
	}
	if api.getDataCalls != before+1 {
		t.Fatalf("expected exactly 1 REST call, got %d extra", api.getDataCalls-before)
	}
}

func TestFetchDataTelemetryEmptyAccCallsREST(t *testing.T) {
	api := &mockAPI{vehicleData: &tesla.VehicleData{
		Vehicle: tesla.Vehicle{State: "online"},
	}}
	c := newTelemetryCollector(api, &mockStore{})
	c.lastTelemetryAt = time.Now()

	before := api.getDataCalls
	_, err := c.fetchData(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if api.getDataCalls != before+1 {
		t.Fatal("expected REST call when accumulator is empty")
	}
}

func TestIntervalAlwaysReturnsStateInterval(t *testing.T) {
	tests := []struct {
		name      string
		telemetry bool
		state     State
	}{
		{"telemetry_driving", true, StateDriving},
		{"telemetry_online", true, StateOnline},
		{"rest_driving", false, StateDriving},
		{"rest_online", false, StateOnline},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var c *Collector
			if tt.telemetry {
				c = newTelemetryCollector(&mockAPI{}, &mockStore{})
				c.lastTelemetryAt = time.Now()
			} else {
				c = newTestCollector(&mockAPI{}, &mockStore{})
			}
			c.state = tt.state
			got := c.interval()
			want := intervalFor(tt.state, c.settings.SuspendMin, 0)
			if got != want {
				t.Fatalf("expected %v, got %v", want, got)
			}
		})
	}
}

func TestTransitionToAsleepResetsAccumulator(t *testing.T) {
	c := newTelemetryCollector(&mockAPI{}, &mockStore{})
	c.state = StateOnline
	c.telemetryAcc.Merge(&tesla.VehicleData{
		Vehicle: tesla.Vehicle{State: "online"},
	})
	if c.telemetryAcc.IsEmpty() {
		t.Fatal("accumulator should be non-empty before transition")
	}

	c.transitionTo(StateAsleep)

	if !c.telemetryAcc.IsEmpty() {
		t.Fatal("accumulator should be empty after transition to Asleep")
	}
}

func TestTransitionToOfflineResetsAccumulator(t *testing.T) {
	c := newTelemetryCollector(&mockAPI{}, &mockStore{})
	c.state = StateOnline
	c.telemetryAcc.Merge(&tesla.VehicleData{
		Vehicle: tesla.Vehicle{State: "online"},
	})

	c.transitionTo(StateOffline)

	if !c.telemetryAcc.IsEmpty() {
		t.Fatal("accumulator should be empty after transition to Offline")
	}
}

func TestTransitionToOnlineKeepsAccumulator(t *testing.T) {
	c := newTelemetryCollector(&mockAPI{}, &mockStore{})
	c.state = StateStart
	c.telemetryAcc.Merge(&tesla.VehicleData{
		Vehicle: tesla.Vehicle{State: "online"},
	})

	c.transitionTo(StateOnline)

	if c.telemetryAcc.IsEmpty() {
		t.Fatal("accumulator should be preserved when transitioning to Online")
	}
}
