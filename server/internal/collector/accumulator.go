package collector

import "github.com/skytt/cyberecho/server/internal/tesla"

// vehicleAccumulator maintains accumulated vehicle state for a single car.
// Fleet Telemetry events contain only changed fields; the accumulator merges
// each partial snapshot into a full picture. Not thread-safe — used from a
// single collector goroutine.
type vehicleAccumulator struct {
	data *tesla.VehicleData
}

func (a *vehicleAccumulator) Merge(partial *tesla.VehicleData) *tesla.VehicleData {
	if partial == nil {
		if a.data == nil {
			return nil
		}
		return tesla.CloneVehicleData(a.data)
	}
	if a.data == nil {
		a.data = tesla.CloneVehicleData(partial)
		return tesla.CloneVehicleData(a.data)
	}
	tesla.MergeVehicleData(a.data, partial)
	return tesla.CloneVehicleData(a.data)
}

func (a *vehicleAccumulator) Latest() *tesla.VehicleData {
	if a.data == nil {
		return nil
	}
	return tesla.CloneVehicleData(a.data)
}

func (a *vehicleAccumulator) IsEmpty() bool {
	return a.data == nil
}

func (a *vehicleAccumulator) Reset() {
	a.data = nil
}

// ReplaceWithREST replaces the accumulator state with REST data while
// preserving telemetry-only fields (e.g. ModuleTempMax/Min) that REST
// responses never include (json:"-"). Without this, a REST fallback
// would null out battery module temps until the next telemetry push.
func (a *vehicleAccumulator) ReplaceWithREST(rest *tesla.VehicleData) *tesla.VehicleData {
	if rest == nil {
		a.data = nil
		return nil
	}
	prev := a.data
	a.data = tesla.CloneVehicleData(rest)
	if prev != nil {
		tesla.CarryTelemetryOnlyFields(a.data, prev)
	}
	return tesla.CloneVehicleData(a.data)
}
