package collector

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"syscall"
	"time"

	"github.com/skytt/cyberecho/server/internal/consts"
	"github.com/skytt/cyberecho/server/internal/convert"
	"github.com/skytt/cyberecho/server/internal/crypto"
	"github.com/skytt/cyberecho/server/internal/geocoding"
	"github.com/skytt/cyberecho/server/internal/model"
	"github.com/skytt/cyberecho/server/internal/repository"
	"github.com/skytt/cyberecho/server/internal/tesla"
)

// Store is the data persistence interface used by the collector.
type Store interface {
	UpsertCar(ctx context.Context, car *model.Car) (*model.Car, error)
	GetCarSettings(ctx context.Context, carID int64) (*model.CarSettings, error)
	InsertPosition(ctx context.Context, pos *model.Position) (int64, error)
	StartState(ctx context.Context, carID int64, state string, date time.Time) (int64, error)
	CloseState(ctx context.Context, id int64, date time.Time) error
	StartDrive(ctx context.Context, carID int64, date time.Time) (int64, error)
	ReopenRecentDrive(ctx context.Context, carID int64, now time.Time, mergeWindow time.Duration) (int64, error)
	CloseDrive(ctx context.Context, id int64) error
	StartChargingProcess(ctx context.Context, carID, positionID int64, date time.Time) (int64, error)
	CompleteChargingProcess(ctx context.Context, id int64, costPerKWh *float64) error
	InsertCharge(ctx context.Context, ch *model.Charge) (int64, error)
	StartUpdate(ctx context.Context, carID int64, date time.Time, version string) (int64, error)
	FinishUpdate(ctx context.Context, id int64, date time.Time) error
	UpdateTeslaCredentialTokens(ctx context.Context, credID int64, accessEnc, refreshEnc []byte, expiresAt time.Time) error

	// Address resolution
	FindAddressByCoords(ctx context.Context, lat, lng float64) (int64, error)
	UpsertAddress(ctx context.Context, addr *model.Address) (int64, error)
	SetDriveAddresses(ctx context.Context, driveID int64, startAddrID, endAddrID *int64) error
	SetChargingProcessAddress(ctx context.Context, cpID int64, addrID int64) error
	DrivePositionCoords(ctx context.Context, driveID int64) (startLat, startLng, endLat, endLng float64, err error)
	ChargingProcessCoords(ctx context.Context, cpID int64) (lat, lng float64, err error)

	// Recovery: find unclosed records from a previous run.
	OpenDrive(ctx context.Context, carID int64) (int64, error)
	OpenChargingProcess(ctx context.Context, carID int64) (int64, error)
	OpenState(ctx context.Context, carID int64) (int64, string, error)
	OpenUpdate(ctx context.Context, carID int64) (int64, error)
}

// Verify *repository.Repo satisfies Store at compile time.
var _ Store = (*repository.Repo)(nil)

// TelemetryEvent carries a decoded Fleet Telemetry push for a single car.
type TelemetryEvent struct {
	Timestamp   time.Time
	VehicleData *tesla.VehicleData
}

type Collector struct {
	carID    int64
	vid      tesla.VehicleID
	api      tesla.API
	store    Store
	settings model.CarSettings
	encKey   []byte
	credID   int64
	refresh  string // decrypted refresh token
	log      *slog.Logger
	cancel   context.CancelFunc

	state            State
	stateRec         stateRecord
	driveID  int64
	chargeID int64
	updateID int64
	lastUsed         time.Time // REST-mode idle tracking for tryToSuspend
	lastTelemetryAt  time.Time // wall-clock of most recent telemetry event (freshness)
	lastPositionAt   time.Time
	unavailableCount int
	unavailableSince time.Time
	lastIdealRange *float64 // for detecting mid-drive charging
	chargerPower   int      // current charger power in kW, for dynamic charging interval

	region   string             // credential region ("cn", "global")
	geocoder geocoding.Geocoder // reverse geocoder (may be nil)

	// Streaming (Owner API)
	streamCh     <-chan tesla.StreamData
	streamCancel context.CancelFunc

	// Fleet Telemetry
	telemetryCh     chan TelemetryEvent
	telemetryAcc    *vehicleAccumulator
	telemetryLastTS time.Time // timestamp of the most recent telemetry event
	dataWatermark   time.Time // monotonic high-water mark; telemetry events at or before this are stale
	lastTickAt      time.Time // throttle telemetry-driven ticks per state
}

func NewCollector(
	carID int64,
	vid tesla.VehicleID,
	api tesla.API,
	store Store,
	settings model.CarSettings,
	encKey []byte,
	credID int64,
	refreshToken string,
	region string,
	geocoder geocoding.Geocoder,
	logger *slog.Logger,
) *Collector {
	c := &Collector{
		carID:    carID,
		vid:      vid,
		api:      api,
		store:    store,
		settings: settings,
		encKey:   encKey,
		credID:   credID,
		refresh:  refreshToken,
		region:   region,
		geocoder: geocoder,
		log:      logger.With("car_id", carID),
		state:    StateStart,
		lastUsed: time.Now(),
	}
	if settings.UseFleetTelemetry {
		c.telemetryCh = make(chan TelemetryEvent, 128)
		c.telemetryAcc = &vehicleAccumulator{}
	}
	return c
}

func (c *Collector) Run(ctx context.Context) {
	ctx, c.cancel = context.WithCancel(ctx)
	c.restoreState(ctx)
	c.log.Info("collector started", "vid", c.vid, "state", c.state,
		"drive_id", c.driveID, "charge_id", c.chargeID,
		"state_id", c.stateRec.id, "update_id", c.updateID,
		"fleet_telemetry", c.settings.UseFleetTelemetry)

	c.tick(ctx)

	// A nil channel blocks forever in select, effectively disabling the case
	// when Fleet Telemetry is off.
	teleCh := c.telemetryCh

	for {
		timer := time.NewTimer(c.interval())
		select {
		case <-ctx.Done():
			timer.Stop()
			c.cleanup(context.Background())
			c.log.Info("collector stopped")
			return
		case <-timer.C:
			c.tick(ctx)
		case sd, ok := <-c.streamCh:
			timer.Stop()
			if ok {
				c.handleStreamEvent(ctx, sd)
			} else {
				c.streamCh = nil
			}
		case te := <-teleCh:
			timer.Stop()
			c.handleTelemetryEvent(ctx, te)
			if time.Since(c.lastTickAt) >= c.telemetryTickThrottle() {
				c.tick(ctx)
				c.lastTickAt = time.Now()
			}
		}
	}
}

func (c *Collector) handleStreamEvent(ctx context.Context, sd tesla.StreamData) {
	switch c.state {
	case StateDriving:
		c.handleStreamData(ctx, sd)
	case StateSuspended:
		c.handleSuspendedStream(ctx, sd)
	}
}

func (c *Collector) Stop() {
	if c.cancel != nil {
		c.cancel()
	}
}

const (
	telemetryProbeInterval = 60 * time.Second

	// Derived from the fastest telemetry push interval (realtime) with a
	// 1-second buffer so we reliably capture each cycle without DB over-writes.
	telemetryDrivingThrottle = time.Duration(consts.TelemetryIntervalRealtime-1) * time.Second
	telemetryDefaultThrottle = 5 * time.Second
)

func (c *Collector) interval() time.Duration {
	return intervalFor(c.state, c.settings.SuspendMin, c.chargerPower)
}

// telemetryTickThrottle returns the minimum interval between ticks when
// driven by telemetry events. Driving needs real-time updates; other
// states benefit from less frequent processing to reduce DB writes.
func (c *Collector) telemetryTickThrottle() time.Duration {
	switch c.state {
	case StateDriving:
		return telemetryDrivingThrottle
	case StateCharging:
		return chargingInterval(c.chargerPower)
	case StateStart, StateAsleep, StateOffline:
		return 0 // always process — state transitions need immediate handling
	default:
		return telemetryDefaultThrottle
	}
}

func (c *Collector) cleanup(_ context.Context) {
	c.stopStreaming()
}

// restoreState recovers in-progress records from the database after a restart.
// Open drive/charge/update take priority over the state table string because
// DBState() maps Driving/Charging/Updating all to "online".
func (c *Collector) restoreState(ctx context.Context) {
	if id, err := c.store.OpenDrive(ctx, c.carID); err == nil && id > 0 {
		c.driveID = id
		c.state = StateDriving
		c.log.Info("resumed open drive", "drive_id", id)
	}

	if id, err := c.store.OpenChargingProcess(ctx, c.carID); err == nil && id > 0 {
		c.chargeID = id
		if c.driveID == 0 {
			c.state = StateCharging
		}
		c.log.Info("resumed open charging process", "charge_id", id)
	}

	if id, err := c.store.OpenUpdate(ctx, c.carID); err == nil && id > 0 {
		c.updateID = id
		if c.driveID == 0 && c.chargeID == 0 {
			c.state = StateUpdating
		}
		c.log.Info("resumed open update", "update_id", id)
	}

	if id, dbState, err := c.store.OpenState(ctx, c.carID); err == nil && id > 0 {
		c.stateRec = stateRecord{id: id, dbState: dbState}
		if c.driveID == 0 && c.chargeID == 0 && c.updateID == 0 {
			c.state = stateFromDB(dbState)
		}
	}
}

func stateFromDB(s string) State {
	switch s {
	case "asleep":
		return StateAsleep
	case "offline":
		return StateOffline
	case "online":
		return StateOnline
	default:
		return StateStart
	}
}

func (c *Collector) transitionTo(new State) {
	c.log.Info("state transition", "from", c.state, "to", new)
	c.state = new
	// Reset tick throttle so the next telemetry event triggers an
	// immediate tick in the new state (e.g. Asleep→Online→Driving).
	c.lastTickAt = time.Time{}
	// Reset idle timer when entering Online so tryToSuspend starts
	// counting from the transition point, not from a stale timestamp.
	if new == StateOnline {
		c.lastUsed = time.Now()
	}
	// Reset accumulator when entering sleep/offline so a bootstrap
	// REST fetch runs when telemetry resumes after wake-up.
	if c.telemetryAcc != nil && (new == StateAsleep || new == StateOffline) {
		c.telemetryAcc.Reset()
	}
}

func (c *Collector) closeCurrentState(ctx context.Context) {
	if c.stateRec.active() {
		c.store.CloseState(ctx, c.stateRec.id, time.Now())
		c.stateRec = stateRecord{}
	}
}

// openState is idempotent: if the DB-level state (online/asleep/offline) hasn't
// changed, the existing record is kept open. This mirrors TeslaMate's start_state
// which returns the existing record when the state atom matches.
func (c *Collector) openState(ctx context.Context, s State) {
	dbState := s.DBState()
	if c.stateRec.active() && c.stateRec.dbState == dbState {
		return
	}
	c.closeCurrentState(ctx)
	id, err := c.store.StartState(ctx, c.carID, dbState, time.Now())
	if err != nil {
		c.log.Error("start state failed", "state", s, "error", err)
		return
	}
	c.stateRec = stateRecord{id: id, dbState: dbState}
}

// tick performs one iteration of the state machine. Both REST and telemetry
// modes use the same state machine; only the data source differs.
func (c *Collector) tick(ctx context.Context) {
	switch c.state {
	case StateStart:
		c.handleStart(ctx)
	case StateOnline:
		c.handleOnline(ctx)
	case StateDriving:
		c.handleDriving(ctx)
	case StateCharging:
		c.handleCharging(ctx)
	case StateUpdating:
		c.handleUpdating(ctx)
	case StateSuspended:
		c.handleSuspended(ctx)
	case StateAsleep:
		c.handleAsleep(ctx)
	case StateOffline:
		c.handleOffline(ctx)
	}
}

// handleTelemetryEvent receives a Fleet Telemetry push and merges it into the
// accumulator. It does NOT make state decisions — the unified state machine
// handlers (handleOnline, handleDriving, etc.) read accumulated data via
// fetchData(). This mirrors how streaming only provides data while the tick
// drives transitions.
func (c *Collector) handleTelemetryEvent(ctx context.Context, te TelemetryEvent) {
	if te.VehicleData == nil {
		return
	}
	// Drop stale events: after a REST fallback the watermark is advanced so
	// buffered historical telemetry events do not overwrite fresh REST data.
	if !c.dataWatermark.IsZero() && !te.Timestamp.After(c.dataWatermark) {
		c.log.Debug("dropping stale telemetry event",
			"event_ts", te.Timestamp, "watermark", c.dataWatermark)
		return
	}
	if c.telemetryAcc == nil {
		c.telemetryAcc = &vehicleAccumulator{}
	}
	// Bootstrap: first event, fill the accumulator with a full REST snapshot
	// so the state machine has complete data from the start.
	if c.telemetryAcc.IsEmpty() {
		c.bootstrapTelemetry(ctx)
	}
	// Log TPMS changes from incoming telemetry for debugging
	if vs := te.VehicleData.VehicleState; vs != nil {
		if vs.TpmsPressureFL != nil || vs.TpmsPressureFR != nil ||
			vs.TpmsPressureRL != nil || vs.TpmsPressureRR != nil {
			c.log.Info("telemetry TPMS received",
				"fl", vs.TpmsPressureFL, "fr", vs.TpmsPressureFR,
				"rl", vs.TpmsPressureRL, "rr", vs.TpmsPressureRR)
		}
	}
	if cl := te.VehicleData.ClimateState; cl != nil {
		if cl.ModuleTempMax != nil || cl.ModuleTempMin != nil {
			c.log.Info("telemetry module temp received",
				"max", cl.ModuleTempMax, "min", cl.ModuleTempMin)
		}
	}
	// Log incoming drive-related fields for diagnostics.
	if c.state == StateDriving {
		if ds := te.VehicleData.DriveState; ds != nil {
			var attrs []any
			if ds.ShiftState != nil {
				attrs = append(attrs, "event_shift", *ds.ShiftState)
			}
			if ds.Speed != nil {
				attrs = append(attrs, "event_speed", *ds.Speed)
			}
			if ds.DebugRawGear != nil {
				attrs = append(attrs, "raw_gear", *ds.DebugRawGear)
			}
			if len(attrs) > 0 {
				c.log.Debug("telemetry driving fields", attrs...)
			}
		}
	}

	staleInterval := intervalFor(c.state, c.settings.SuspendMin, c.chargerPower)
	wasStale := !c.lastTelemetryAt.IsZero() && time.Since(c.lastTelemetryAt) >= staleInterval
	c.telemetryAcc.Merge(te.VehicleData)
	c.telemetryLastTS = te.Timestamp
	c.dataWatermark = te.Timestamp
	c.lastTelemetryAt = time.Now()
	if wasStale {
		c.log.Info("telemetry resumed after REST fallback", "ts", te.Timestamp)
	} else {
		c.log.Debug("telemetry event merged", "ts", te.Timestamp)
	}
}

func (c *Collector) handleStart(ctx context.Context) {
	// In telemetry mode, skip the REST call if fresh telemetry data exists.
	// "Fresh" means a telemetry event arrived within the last probe interval,
	// confirming the car is actively pushing data (= online).
	if c.settings.UseFleetTelemetry && c.telemetryAcc != nil && !c.telemetryAcc.IsEmpty() &&
		time.Since(c.lastTelemetryAt) < telemetryProbeInterval {
		c.identifyCar(ctx)
		c.openState(ctx, StateOnline)
		c.transitionTo(StateOnline)
		return
	}

	v, err := c.api.GetVehicle(ctx, c.vid)
	if err != nil {
		if c.handleAPIError(ctx, err) {
			return
		}
		c.log.Error("get vehicle failed", "error", err)
		return
	}

	switch v.State {
	case consts.VehicleStateOnline:
		c.identifyCar(ctx)
		c.openState(ctx, StateOnline)
		c.transitionTo(StateOnline)
	case consts.VehicleStateAsleep:
		c.openState(ctx, StateAsleep)
		c.transitionTo(StateAsleep)
	case consts.VehicleStateOffline:
		c.openState(ctx, StateOffline)
		c.transitionTo(StateOffline)
	}
}

func (c *Collector) handleOnline(ctx context.Context) {
	vd, err := c.fetchData(ctx)
	if err != nil {
		if errors.Is(err, tesla.ErrVehicleUnavailable) || errors.Is(err, tesla.ErrVehicleOffline) {
			c.log.Info("vehicle unavailable while online, re-probing")
			c.transitionTo(StateStart)
			return
		}
		if c.handleAPIError(ctx, err) {
			return
		}
		c.log.Error("get vehicle_data failed", "error", err)
		return
	}
	ts := c.dataTime()

	if time.Since(c.lastPositionAt) >= consts.PositionThrottleInterval {
		pos := VehicleDataToPositionAt(c.carID, vd, nil, ts)
		if _, err := c.store.InsertPosition(ctx, pos); err != nil {
			c.log.Error("insert position failed", "error", err)
		}
		c.lastPositionAt = time.Now()
	}

	if isDriving(vd) {
		c.startDrive(ctx, vd)
		return
	}

	if isCharging(vd) {
		c.startCharging(ctx, vd)
		return
	}

	if isUpdating(vd) {
		id, err := c.store.StartUpdate(ctx, c.carID, time.Now(), vd.VehicleState.SoftwareUpdate.Version)
		if err == nil {
			c.updateID = id
		}
		c.openState(ctx, StateUpdating)
		c.transitionTo(StateUpdating)
		return
	}

	switch vd.State {
	case consts.VehicleStateAsleep:
		c.openState(ctx, StateAsleep)
		c.transitionTo(StateAsleep)
		return
	case consts.VehicleStateOffline:
		c.openState(ctx, StateOffline)
		c.transitionTo(StateOffline)
		return
	}

	if !c.settings.UseFleetTelemetry {
		c.tryToSuspend(ctx, vd)
	}
}

func (c *Collector) handleDriving(ctx context.Context) {
	vd, err := c.fetchData(ctx)
	if err != nil {
		if errors.Is(err, tesla.ErrVehicleUnavailable) || errors.Is(err, tesla.ErrVehicleOffline) {
			if c.unavailableCount == 0 {
				c.unavailableSince = time.Now()
			}
			c.unavailableCount++
			if time.Since(c.unavailableSince).Minutes() >= consts.DriveTimeoutMin {
				c.log.Warn("drive timeout, vehicle unavailable too long")
				c.endDrive(ctx)
				c.transitionTo(StateStart)
			}
			return
		}
		c.handleAPIError(ctx, err)
		return
	}

	if c.unavailableCount > 0 {
		offlineMin := time.Since(c.unavailableSince).Minutes()
		newRange := idealRange(vd)
		if c.lastIdealRange != nil && newRange != nil &&
			*newRange-*c.lastIdealRange > consts.MidDriveChargeRangeDelta && offlineMin >= consts.MidDriveChargeOfflineMin {
			c.log.Info("mid-drive charging detected", "range_delta", *newRange-*c.lastIdealRange)
			c.endDrive(ctx)
			c.startCharging(ctx, vd)
			c.unavailableCount = 0
			c.lastIdealRange = nil
			return
		}
		c.unavailableCount = 0
	}

	ts := c.dataTime()
	driving := isDriving(vd)

	// Debug: log drive state fields to help diagnose premature drive endings.
	if !driving {
		var shift string
		var speed int
		if ds := vd.DriveState; ds != nil {
			if ds.ShiftState != nil {
				shift = *ds.ShiftState
			}
			if ds.Speed != nil {
				speed = *ds.Speed
			}
		}
		c.log.Debug("drive state check",
			"is_driving", driving, "shift", shift, "speed", speed,
			"drive_state_nil", vd.DriveState == nil)
	}

	if driving {
		pos := VehicleDataToPositionAt(c.carID, vd, &c.driveID, ts)
		c.store.InsertPosition(ctx, pos)
		c.lastIdealRange = idealRange(vd)
		return
	}

	pos := VehicleDataToPositionAt(c.carID, vd, &c.driveID, ts)
	c.store.InsertPosition(ctx, pos)
	c.endDrive(ctx)
	c.transitionTo(StateStart)
}

func (c *Collector) handleCharging(ctx context.Context) {
	vd, err := c.fetchData(ctx)
	if err != nil {
		if errors.Is(err, tesla.ErrVehicleUnavailable) || errors.Is(err, tesla.ErrVehicleOffline) {
			return
		}
		c.handleAPIError(ctx, err)
		return
	}

	ts := c.dataTime()
	if isCharging(vd) {
		ch := VehicleDataToChargeAt(c.chargeID, vd, ts)
		if ch != nil {
			c.store.InsertCharge(ctx, ch)
			if ch.ChargerPower != nil {
				c.chargerPower = *ch.ChargerPower
			}
		}
		return
	}

	if vd.State == consts.VehicleStateAsleep {
		c.endCharging(ctx)
		c.openState(ctx, StateAsleep)
		c.transitionTo(StateAsleep)
		return
	}

	ch := VehicleDataToChargeAt(c.chargeID, vd, ts)
	if ch != nil {
		c.store.InsertCharge(ctx, ch)
	}
	pos := VehicleDataToPositionAt(c.carID, vd, nil, ts)
	c.store.InsertPosition(ctx, pos)
	c.endCharging(ctx)
	c.transitionTo(StateStart)
}

func (c *Collector) handleUpdating(ctx context.Context) {
	// Always use REST to check update status because SoftwareUpdate is not a
	// telemetry field — the accumulator would keep stale "installing" forever.
	vd, err := c.api.GetVehicleData(ctx, c.vid)
	if err != nil {
		if errors.Is(err, tesla.ErrVehicleUnavailable) || errors.Is(err, tesla.ErrVehicleOffline) {
			// Vehicle is unreachable. Use lightweight GetVehicle to check if it
			// went to sleep/offline — a sleeping car cannot be installing, so
			// the update must have completed.
			c.finishUpdateIfAsleep(ctx)
			return
		}
		c.handleAPIError(ctx, err)
		return
	}

	// Refresh the accumulator with REST data so other handlers have fresh state
	// after transitioning out of updating.
	if c.telemetryAcc != nil && c.settings.UseFleetTelemetry {
		c.telemetryAcc.ReplaceWithREST(vd)
		c.dataWatermark = time.Now()
		c.telemetryLastTS = time.Time{}
	}

	if isUpdating(vd) {
		return
	}

	c.finishUpdate(ctx)
	c.openState(ctx, StateOnline)
	c.transitionTo(StateOnline)
}

func (c *Collector) finishUpdateIfAsleep(ctx context.Context) {
	v, err := c.api.GetVehicle(ctx, c.vid)
	if err != nil {
		c.log.Warn("GetVehicle failed while updating", "error", err)
		return
	}

	switch v.State {
	case consts.VehicleStateAsleep, consts.VehicleStateOffline:
		// A vehicle cannot be asleep/offline while actively installing.
		c.log.Info("vehicle asleep/offline during update, finishing update",
			"vehicle_state", v.State)
		c.finishUpdate(ctx)
		c.transitionTo(StateStart)
	default:
		// Still online but GetVehicleData timed out — transient, retry next tick.
		c.log.Debug("vehicle online but unavailable during update, retrying")
	}
}

func (c *Collector) finishUpdate(ctx context.Context) {
	if c.updateID > 0 {
		c.store.FinishUpdate(ctx, c.updateID, time.Now())
		c.updateID = 0
	}
}

func (c *Collector) handleSuspended(ctx context.Context) {
	v, err := c.api.GetVehicle(ctx, c.vid)
	if err != nil {
		c.handleAPIError(ctx, err)
		return
	}

	switch v.State {
	case consts.VehicleStateAsleep:
		c.stopStreaming()
		c.openState(ctx, StateAsleep)
		c.transitionTo(StateAsleep)
	case consts.VehicleStateOffline:
		c.stopStreaming()
		c.openState(ctx, StateOffline)
		c.transitionTo(StateOffline)
	case consts.VehicleStateOnline:
		c.log.Debug("vehicle still awake in suspended, continuing to wait")
	}
}

func (c *Collector) handleSuspendedStream(_ context.Context, sd tesla.StreamData) {
	if isDrivingShift(sd.ShiftState) {
		c.log.Info("driving detected via stream in suspended")
		c.stopStreaming()
		c.transitionTo(StateStart)
		return
	}
	if sd.Power != nil && *sd.Power != 0 {
		c.log.Info("activity detected via stream in suspended", "power", *sd.Power)
		c.stopStreaming()
		c.transitionTo(StateStart)
	}
}

func (c *Collector) handleAsleep(ctx context.Context) {
	c.handleSleepOrOffline(ctx)
}

func (c *Collector) handleOffline(ctx context.Context) {
	c.handleSleepOrOffline(ctx)
}

func (c *Collector) handleSleepOrOffline(ctx context.Context) {
	// In telemetry mode, data only arrives when the car is awake. If the
	// accumulator has fresh data (event within probe interval), the car woke
	// up — transition to online. The accumulator is reset on every
	// sleep/offline transition, so non-empty + fresh implies a real wake-up.
	if c.settings.UseFleetTelemetry && c.telemetryAcc != nil && !c.telemetryAcc.IsEmpty() &&
		time.Since(c.lastTelemetryAt) < telemetryProbeInterval {
		c.openState(ctx, StateOnline)
		c.transitionTo(StateOnline)
		return
	}

	v, err := c.api.GetVehicle(ctx, c.vid)
	if err != nil {
		c.handleAPIError(ctx, err)
		return
	}

	switch v.State {
	case consts.VehicleStateOnline:
		c.identifyCar(ctx)
		c.openState(ctx, StateOnline)
		c.transitionTo(StateOnline)
	case consts.VehicleStateAsleep:
		if c.state != StateAsleep {
			c.openState(ctx, StateAsleep)
			c.transitionTo(StateAsleep)
		}
	case consts.VehicleStateOffline:
		if c.state != StateOffline {
			c.openState(ctx, StateOffline)
			c.transitionTo(StateOffline)
		}
	}
}

// --- drive/charge lifecycle ---

func (c *Collector) startDrive(ctx context.Context, vd *tesla.VehicleData) {
	ts := c.dataTime()

	// Use wall-clock for merge window comparison since CloseDrive writes
	// end_date from MAX(positions.date) which may use telemetry timestamps,
	// but the important thing is elapsed real time since the drive ended.
	now := time.Now()
	reopened, err := c.store.ReopenRecentDrive(ctx, c.carID, now, consts.DriveMergeWindow)
	if err != nil {
		c.log.Warn("reopen recent drive check failed", "error", err)
	}
	if reopened > 0 {
		c.driveID = reopened
		c.log.Info("merged into recent drive", "drive_id", reopened)
	} else {
		id, err := c.store.StartDrive(ctx, c.carID, ts)
		if err != nil {
			c.log.Error("start drive failed", "error", err)
			return
		}
		c.driveID = id
		c.log.Info("new drive started", "drive_id", id)
	}
	c.unavailableCount = 0
	c.lastIdealRange = idealRange(vd)

	pos := VehicleDataToPositionAt(c.carID, vd, &c.driveID, ts)
	c.store.InsertPosition(ctx, pos)

	c.openState(ctx, StateDriving)
	c.transitionTo(StateDriving)

	// Geocode start address immediately (end address geocoded at endDrive)
	if reopened == 0 {
		go c.geocodeDriveStart(ctx, c.driveID, pos.Latitude, pos.Longitude)
	}

	if c.settings.UseStreamingAPI && !c.settings.UseFleetTelemetry {
		c.startStreaming(ctx)
	}
}

func (c *Collector) endDrive(ctx context.Context) {
	c.stopStreaming()
	if c.driveID > 0 {
		c.log.Info("ending drive", "drive_id", c.driveID)
		if err := c.store.CloseDrive(ctx, c.driveID); err != nil {
			c.log.Error("close drive failed", "error", err)
		}
		c.geocodeDriveEnd(ctx, c.driveID)
		c.driveID = 0
	}
}

func (c *Collector) startCharging(ctx context.Context, vd *tesla.VehicleData) {
	ts := c.dataTime()
	pos := VehicleDataToPositionAt(c.carID, vd, nil, ts)
	posID, err := c.store.InsertPosition(ctx, pos)
	if err != nil {
		c.log.Error("insert charge position failed", "error", err)
		return
	}

	id, err := c.store.StartChargingProcess(ctx, c.carID, posID, ts)
	if err != nil {
		c.log.Error("start charging failed", "error", err)
		return
	}
	c.chargeID = id

	c.geocodeChargingProcess(ctx, c.chargeID)

	ch := VehicleDataToChargeAt(c.chargeID, vd, ts)
	if ch != nil {
		c.store.InsertCharge(ctx, ch)
	}

	c.openState(ctx, StateCharging)
	c.transitionTo(StateCharging)
}

func (c *Collector) endCharging(ctx context.Context) {
	if c.chargeID > 0 {
		var costPerKWh *float64
		if cs, err := c.store.GetCarSettings(ctx, c.carID); err == nil {
			costPerKWh = cs.DefaultCostPerKWh
		}
		if err := c.store.CompleteChargingProcess(ctx, c.chargeID, costPerKWh); err != nil {
			c.log.Error("complete charging failed", "error", err)
		}
		c.chargeID = 0
		c.chargerPower = 0
	}
}

// --- geocoding ---

func (c *Collector) resolveAddress(ctx context.Context, lat, lng float64) *int64 {
	if c.geocoder == nil || geocoding.IsNearZero(lat, lng) {
		return nil
	}

	if existing, err := c.store.FindAddressByCoords(ctx, lat, lng); err == nil && existing > 0 {
		return &existing
	}

	addr, err := c.geocoder.ReverseGeocode(ctx, lat, lng)
	if err != nil {
		c.log.Warn("reverse geocode failed", "lat", lat, "lng", lng, "error", err)
		return nil
	}
	id, err := c.store.UpsertAddress(ctx, addr.ToModel(lat, lng))
	if err != nil {
		c.log.Warn("upsert address failed", "error", err)
		return nil
	}
	return &id
}

// geocodeDriveStart resolves and sets only the start address.
func (c *Collector) geocodeDriveStart(ctx context.Context, driveID int64, lat, lng float64) {
	startAddr := c.resolveAddress(ctx, lat, lng)
	if startAddr != nil {
		if err := c.store.SetDriveAddresses(ctx, driveID, startAddr, nil); err != nil {
			c.log.Warn("set drive start address failed", "error", err)
		}
	}
}

// geocodeDriveEnd resolves and sets only the end address (after CloseDrive).
func (c *Collector) geocodeDriveEnd(ctx context.Context, driveID int64) {
	_, _, endLat, endLng, err := c.store.DrivePositionCoords(ctx, driveID)
	if err != nil {
		c.log.Warn("get drive end coords failed", "drive_id", driveID, "error", err)
		return
	}
	endAddr := c.resolveAddress(ctx, endLat, endLng)
	if endAddr != nil {
		if err := c.store.SetDriveAddresses(ctx, driveID, nil, endAddr); err != nil {
			c.log.Warn("set drive end address failed", "error", err)
		}
	}
}

func (c *Collector) geocodeChargingProcess(ctx context.Context, cpID int64) {
	lat, lng, err := c.store.ChargingProcessCoords(ctx, cpID)
	if err != nil {
		c.log.Warn("get charge coords failed", "cp_id", cpID, "error", err)
		return
	}
	addrID := c.resolveAddress(ctx, lat, lng)
	if addrID != nil {
		if err := c.store.SetChargingProcessAddress(ctx, cpID, *addrID); err != nil {
			c.log.Warn("set charge address failed", "error", err)
		}
	}
}

// --- suspend logic ---

func (c *Collector) tryToSuspend(ctx context.Context, vd *tesla.VehicleData) {
	if !CanFallAsleep(vd, c.settings.ReqNotUnlocked) {
		c.lastUsed = time.Now()
		return
	}

	idleMin := time.Since(c.lastUsed).Minutes()
	if idleMin < float64(c.settings.SuspendAfterIdleMin) {
		return
	}

	c.log.Info("suspending vehicle", "idle_min", int(idleMin))
	if c.settings.UseStreamingAPI && !c.settings.UseFleetTelemetry && c.streamCh == nil {
		c.startStreaming(ctx)
	}
	c.openState(ctx, StateSuspended)
	c.transitionTo(StateSuspended)
}

// --- streaming ---

func (c *Collector) startStreaming(ctx context.Context) {
	c.stopStreaming()
	streamCtx, cancel := context.WithCancel(ctx)
	ch := make(chan tesla.StreamData, consts.StreamChannelBuffer)
	c.streamCh = ch
	c.streamCancel = cancel

	go func() {
		defer close(ch)
		delay := consts.StreamReconnectDelay
		for {
			start := time.Now()
			err := c.api.StreamVehicle(streamCtx, c.vid, ch)
			if streamCtx.Err() != nil {
				return
			}
			if time.Since(start) > 30*time.Second {
				delay = consts.StreamReconnectDelay
			}
			if errors.Is(err, tesla.ErrStreamingNotSupported) {
				c.log.Info("streaming not supported by current tesla api", "error", err)
				return
			}
			if errors.Is(err, tesla.ErrTokenExpired) {
				c.log.Warn("stream token expired, refreshing", "error", err)
				if refreshErr := c.refreshTokens(streamCtx); refreshErr != nil {
					c.log.Error("stream token refresh failed", "error", refreshErr)
				}
			}
			c.log.Warn("stream disconnected, will retry", "error", err, "backoff", delay)
			select {
			case <-streamCtx.Done():
				return
			case <-time.After(delay):
			}
			if delay < consts.StreamMaxBackoff {
				delay *= 2
			}
		}
	}()
}

func (c *Collector) stopStreaming() {
	if c.streamCancel != nil {
		c.log.Info("stream disconnecting")
		c.streamCancel()
		c.streamCancel = nil
		c.streamCh = nil
	}
}

func (c *Collector) handleStreamData(ctx context.Context, sd tesla.StreamData) {
	if isDrivingShift(sd.ShiftState) {
		pos := StreamDataToPosition(c.carID, sd, &c.driveID)
		c.store.InsertPosition(ctx, pos)
	} else {
		// Shift to P detected via stream — do a REST fetch to confirm
		c.stopStreaming()
	}
}

// --- car identification ---

func (c *Collector) identifyCar(ctx context.Context) {
	vd, err := c.api.GetVehicleData(ctx, c.vid)
	if err != nil || vd == nil {
		return
	}

	car := &model.Car{EID: c.vid.ID}
	if vd.VehicleConfig != nil && vd.VehicleConfig.CarType != nil {
		m, eff := IdentifyModel(*vd.VehicleConfig.CarType)
		car.Model = m
		car.Efficiency = eff
		if vd.VehicleConfig.TrimBadging != nil {
			car.TrimBadging = *vd.VehicleConfig.TrimBadging
		}
		if vd.VehicleConfig.ExteriorColor != nil {
			car.ExteriorColor = *vd.VehicleConfig.ExteriorColor
		}
		if vd.VehicleConfig.WheelType != nil {
			car.WheelType = *vd.VehicleConfig.WheelType
		}
		if vd.VehicleConfig.SpoilerType != nil {
			car.SpoilerType = *vd.VehicleConfig.SpoilerType
		}
	}
	c.store.UpsertCar(ctx, car)

	pos := VehicleDataToPosition(c.carID, vd, nil)
	if _, err := c.store.InsertPosition(ctx, pos); err == nil {
		c.lastPositionAt = time.Now()
	}
}

// --- error handling ---

func (c *Collector) handleAPIError(ctx context.Context, err error) bool {
	switch {
	case errors.Is(err, tesla.ErrUnauthorized) || errors.Is(err, tesla.ErrTokenExpired):
		c.log.Warn("token expired, refreshing")
		if refreshErr := c.refreshTokens(ctx); refreshErr != nil {
			c.log.Error("token refresh failed, stopping collector", "error", refreshErr)
			c.Stop()
			return true
		}
		return true
	case errors.Is(err, tesla.ErrVehicleNotFound):
		c.log.Error("vehicle not found, stopping collector")
		c.Stop()
		return true
	}

	var rl *tesla.RateLimitedError
	if errors.As(err, &rl) {
		c.log.Warn("rate limited", "retry_after", rl.RetryAfter)
		time.Sleep(rl.RetryAfter)
		return true
	}
	return false
}

const refreshTokenMaxAttempts = 4

// refreshTokenBackoffBase sleeps between attempts after a transient failure (1s, 2s, 4s).
var refreshTokenBackoffBase = time.Second

func isTransientRefreshNetworkError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, context.Canceled) {
		return false
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return true
	}
	var ne net.Error
	if errors.As(err, &ne) && ne.Timeout() {
		return true
	}
	var opErr *net.OpError
	if errors.As(err, &opErr) && opErr.Err != nil {
		var errno syscall.Errno
		if errors.As(opErr.Err, &errno) {
			switch errno {
			case syscall.ECONNRESET, syscall.ETIMEDOUT, syscall.EPIPE, syscall.ECONNABORTED:
				return true
			}
		}
	}
	return false
}

func (c *Collector) refreshTokens(ctx context.Context) error {
	var lastErr error
	for attempt := 1; attempt <= refreshTokenMaxAttempts; attempt++ {
		tok, err := c.api.RefreshToken(ctx, c.refresh)
		if err == nil {
			c.api.SetToken(tok.AccessToken)
			c.refresh = tok.RefreshToken

			accessEnc, encErr := crypto.Encrypt(c.encKey, []byte(tok.AccessToken))
			if encErr != nil {
				return encErr
			}
			refreshEnc, encErr := crypto.Encrypt(c.encKey, []byte(tok.RefreshToken))
			if encErr != nil {
				return encErr
			}
			return c.store.UpdateTeslaCredentialTokens(ctx, c.credID, accessEnc, refreshEnc, tok.ExpiresAt)
		}
		lastErr = err
		if attempt == refreshTokenMaxAttempts || !isTransientRefreshNetworkError(err) {
			return err
		}
		backoff := refreshTokenBackoffBase * time.Duration(1<<uint(attempt-1))
		c.log.Warn("token refresh transient error, retrying", "attempt", attempt, "max", refreshTokenMaxAttempts, "backoff", backoff, "error", err)
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(backoff):
		}
	}
	return lastErr
}

// --- data acquisition ---

// fetchData returns vehicle data for the current tick. In telemetry mode it
// uses accumulated data when freshly updated (within one state polling
// interval), otherwise transparently falls back to REST. Timer-driven ticks
// naturally exceed this threshold, ensuring REST is always used as fallback
// when telemetry stops. In REST-only mode it always calls the Tesla API.
func (c *Collector) fetchData(ctx context.Context) (*tesla.VehicleData, error) {
	if !c.settings.UseFleetTelemetry {
		return c.api.GetVehicleData(ctx, c.vid)
	}
	stateInterval := intervalFor(c.state, c.settings.SuspendMin, c.chargerPower)
	if c.telemetryAcc != nil && !c.telemetryAcc.IsEmpty() &&
		time.Since(c.lastTelemetryAt) < stateInterval {
		return c.telemetryAcc.Latest(), nil
	}
	c.log.Info("telemetry stale, REST fallback", "state", c.state,
		"last_telemetry", c.lastTelemetryAt)
	vd, err := c.api.GetVehicleData(ctx, c.vid)
	if err != nil {
		return nil, err
	}
	if c.telemetryAcc != nil {
		c.telemetryAcc.ReplaceWithREST(vd)
	}
	c.dataWatermark = time.Now()
	c.telemetryLastTS = time.Time{}
	return vd, nil
}

// bootstrapTelemetry fetches a full REST snapshot on the first telemetry event,
// so the accumulator starts with complete data (all sub-structs populated).
// Without this, the first few ticks would have incomplete data because telemetry
// only sends changed fields.
func (c *Collector) bootstrapTelemetry(ctx context.Context) {
	vd, err := c.api.GetVehicleData(ctx, c.vid)
	if err != nil {
		c.log.Warn("telemetry bootstrap REST fetch failed", "error", err)
		return
	}
	c.telemetryAcc.Merge(vd)
	c.log.Info("telemetry bootstrapped from REST")
}

// dataTime returns the timestamp to use for DB records. In telemetry mode it
// returns the event timestamp; in REST mode it returns now.
func (c *Collector) dataTime() time.Time {
	if c.settings.UseFleetTelemetry && !c.telemetryLastTS.IsZero() {
		return c.telemetryLastTS
	}
	return time.Now()
}

// --- helpers ---

func idealRange(vd *tesla.VehicleData) *float64 {
	if vd.ChargeState == nil {
		return nil
	}
	return convert.MilesToKm(vd.ChargeState.IdealBatteryRange)
}

func isDrivingShift(shift *string) bool {
	if shift == nil {
		return false
	}
	return *shift == consts.ShiftDrive || *shift == consts.ShiftNeutral || *shift == consts.ShiftReverse
}

// isDriving checks if the vehicle is driving. ShiftState is authoritative;
// Speed > 0 is a fallback for accumulated telemetry where ShiftState may
// arrive in a separate event from Speed.
func isDriving(vd *tesla.VehicleData) bool {
	if vd.DriveState == nil {
		return false
	}
	if isDrivingShift(vd.DriveState.ShiftState) {
		return true
	}
	return vd.DriveState.Speed != nil && *vd.DriveState.Speed > 0
}

// isCharging checks if the vehicle is charging. ChargingState is authoritative
// when present; ChargerPower > 0 is a fallback only when ChargingState has not
// been received yet (nil).
func isCharging(vd *tesla.VehicleData) bool {
	if vd.ChargeState == nil {
		return false
	}
	if vd.ChargeState.ChargingState != nil {
		s := *vd.ChargeState.ChargingState
		return s == consts.ChargingStateStarting || s == consts.ChargingStateCharging
	}
	return vd.ChargeState.ChargerPower != nil && *vd.ChargeState.ChargerPower > 0
}

func isUpdating(vd *tesla.VehicleData) bool {
	if vd.VehicleState == nil || vd.VehicleState.SoftwareUpdate == nil {
		return false
	}
	return vd.VehicleState.SoftwareUpdate.Status == consts.UpdateStatusInstalling
}
