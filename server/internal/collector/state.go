package collector

import (
	"time"

	"github.com/skytt/cyberecho/server/internal/consts"
)

// stateRecord tracks the currently open row in the states table.
// Zero value means no record is open.
type stateRecord struct {
	id      int64
	dbState string // "online", "asleep", or "offline"
}

func (r stateRecord) active() bool { return r.id > 0 }

type State int

const (
	StateStart State = iota
	StateOnline
	StateDriving
	StateCharging
	StateUpdating
	StateSuspended
	StateAsleep
	StateOffline
)

var stateNames = [...]string{
	"start", "online", "driving", "charging",
	"updating", "suspended", "asleep", "offline",
}

func (s State) String() string {
	if int(s) < len(stateNames) {
		return stateNames[s]
	}
	return "unknown"
}

// DBState returns the state string stored in the states table.
// Driving/Charging/Updating/Suspended are all "online" from DB perspective.
func (s State) DBState() string {
	switch s {
	case StateAsleep:
		return consts.VehicleStateAsleep
	case StateOffline:
		return consts.VehicleStateOffline
	default:
		return consts.VehicleStateOnline
	}
}

func intervalFor(s State, suspendMin int, chargerPower int) time.Duration {
	switch s {
	case StateStart:
		return consts.IntervalStart
	case StateOnline:
		return consts.IntervalOnline
	case StateDriving:
		return consts.IntervalDriving
	case StateCharging:
		return chargingInterval(chargerPower)
	case StateUpdating:
		return consts.IntervalUpdating
	case StateSuspended:
		return time.Duration(suspendMin) * time.Minute
	case StateAsleep, StateOffline:
		return consts.IntervalAsleep
	default:
		return consts.IntervalDefault
	}
}

// chargingInterval returns a polling interval based on charger power.
// Higher power → more frequent polling. Clamped to [ChargingIntervalMin, ChargingIntervalMax].
func chargingInterval(power int) time.Duration {
	if power <= 0 {
		return consts.ChargingIntervalMin
	}
	sec := consts.ChargingIntervalNumerator / power
	d := time.Duration(sec) * time.Second
	if d < consts.ChargingIntervalMin {
		return consts.ChargingIntervalMin
	}
	if d > consts.ChargingIntervalMax {
		return consts.ChargingIntervalMax
	}
	return d
}
