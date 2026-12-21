package telemetry

import (
	"errors"
	"time"

	"github.com/skytt/cyberecho/server/internal/tesla"
)

// ErrSkipEvent is returned by an EventHandler to silently acknowledge an event
// without processing it (e.g., unknown VIN). The WebSocket layer sends a
// normal ACK back to Tesla rather than an error.
var ErrSkipEvent = errors.New("telemetry: skip event")

type Event struct {
	VIN          string
	Timestamp    time.Time
	VehicleState string
	VehicleData  *tesla.VehicleData
}
