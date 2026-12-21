package consts

import "time"

// Polling intervals per collector state.
const (
	IntervalStart    = 30 * time.Second
	IntervalOnline   = 15 * time.Second
	IntervalDriving  = 2500 * time.Millisecond
	IntervalUpdating = 15 * time.Second
	IntervalAsleep   = 30 * time.Second
	IntervalDefault  = 15 * time.Second
)

// Charging interval tuning. Actual interval = ChargingIntervalNumerator / power,
// clamped to [ChargingIntervalMin, ChargingIntervalMax].
const (
	ChargingIntervalMin       = 5 * time.Second
	ChargingIntervalMax       = 20 * time.Second
	ChargingIntervalNumerator = 250
)

// Timeouts and thresholds.
const (
	DriveTimeoutMin = 15.0 // minutes before an unavailable drive is timed out
	DriveMergeWindow = 5 * time.Minute // reopen a recently-closed drive instead of creating new one
	PositionThrottleInterval = 5 * time.Minute // min gap between idle position records
	MidDriveChargeRangeDelta = 5.0             // km range increase that implies mid-drive charging
	MidDriveChargeOfflineMin = 5.0             // minutes offline before range increase counts
	StreamReconnectDelay     = 5 * time.Second
	StreamMaxBackoff         = 10 * time.Minute
	StreamChannelBuffer      = 16
)

// Fleet Telemetry push intervals (seconds). Shared between the API binary
// (which configures telemetry fields) and the collector binary (which
// derives tick/position throttles from the fastest tier).
const (
	TelemetryIntervalRealtime = 5  // driving-critical: location, speed, shift
	TelemetryIntervalActive   = 10 // charging/climate: state changes, power readings
	TelemetryIntervalPassive  = 30 // slow-changing: range, TPMS, settings
)

// Position downsampling for drive detail responses.
const (
	LongDriveThresholdMin      = 45   // drives longer than this use 1-per-second sampling
	ShortDrivePositionBucketMs = 500  // 500ms bucket → ~2 positions/sec for short drives
	LongDrivePositionBucketMs  = 1000 // 1000ms bucket → ~1 position/sec for long drives
)
