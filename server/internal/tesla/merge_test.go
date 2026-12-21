package tesla

import "testing"

func TestCarryTelemetryOnlyFieldsClimate(t *testing.T) {
	t.Parallel()
	prev := &VehicleData{
		ClimateState: &ClimateState{
			ModuleTempMax: fp(35.0),
			ModuleTempMin: fp(28.0),
		},
	}
	dst := &VehicleData{
		ClimateState: &ClimateState{
			InsideTemp:  fp(22.0),
			OutsideTemp: fp(30.0),
		},
	}

	CarryTelemetryOnlyFields(dst, prev)

	if dst.ClimateState.ModuleTempMax == nil || *dst.ClimateState.ModuleTempMax != 35.0 {
		t.Fatalf("ModuleTempMax = %v, want 35.0", dst.ClimateState.ModuleTempMax)
	}
	if dst.ClimateState.ModuleTempMin == nil || *dst.ClimateState.ModuleTempMin != 28.0 {
		t.Fatalf("ModuleTempMin = %v, want 28.0", dst.ClimateState.ModuleTempMin)
	}
	if *dst.ClimateState.InsideTemp != 22.0 {
		t.Fatal("REST InsideTemp should be preserved")
	}
}

func TestCarryTelemetryOnlyFieldsChargeEnergy(t *testing.T) {
	t.Parallel()
	prev := &VehicleData{
		ChargeState: &ChargeState{
			ChargeEnergyUsedAC: fp(12.5),
		},
	}
	dst := &VehicleData{
		ChargeState: &ChargeState{
			BatteryLevel: ip(80),
		},
	}

	CarryTelemetryOnlyFields(dst, prev)

	if dst.ChargeState.ChargeEnergyUsedAC == nil || *dst.ChargeState.ChargeEnergyUsedAC != 12.5 {
		t.Fatalf("ChargeEnergyUsedAC = %v, want 12.5", dst.ChargeState.ChargeEnergyUsedAC)
	}
	if *dst.ChargeState.BatteryLevel != 80 {
		t.Fatal("REST BatteryLevel should be preserved")
	}
}

func TestCarryTelemetryOnlyFieldsDoesNotOverwrite(t *testing.T) {
	t.Parallel()
	prev := &VehicleData{
		ClimateState: &ClimateState{
			ModuleTempMax: fp(35.0),
		},
	}
	dst := &VehicleData{
		ClimateState: &ClimateState{
			ModuleTempMax: fp(40.0),
		},
	}

	CarryTelemetryOnlyFields(dst, prev)

	if *dst.ClimateState.ModuleTempMax != 40.0 {
		t.Fatalf("should not overwrite existing value: got %v, want 40.0", *dst.ClimateState.ModuleTempMax)
	}
}

func TestCarryTelemetryOnlyFieldsCreatesSubStruct(t *testing.T) {
	t.Parallel()
	prev := &VehicleData{
		ClimateState: &ClimateState{
			ModuleTempMax: fp(35.0),
		},
	}
	dst := &VehicleData{}

	CarryTelemetryOnlyFields(dst, prev)

	if dst.ClimateState == nil {
		t.Fatal("should create ClimateState when prev has telemetry-only fields")
	}
	if *dst.ClimateState.ModuleTempMax != 35.0 {
		t.Fatalf("ModuleTempMax = %v, want 35.0", *dst.ClimateState.ModuleTempMax)
	}
}

func TestCarryTelemetryOnlyFieldsNilSafe(t *testing.T) {
	t.Parallel()
	CarryTelemetryOnlyFields(nil, nil)
	CarryTelemetryOnlyFields(&VehicleData{}, nil)
	CarryTelemetryOnlyFields(nil, &VehicleData{})
}

func TestCarryTelemetryOnlyFieldsIsolation(t *testing.T) {
	t.Parallel()
	prev := &VehicleData{
		ClimateState: &ClimateState{
			ModuleTempMax: fp(35.0),
		},
	}
	dst := &VehicleData{ClimateState: &ClimateState{}}

	CarryTelemetryOnlyFields(dst, prev)

	*prev.ClimateState.ModuleTempMax = 99.0
	if *dst.ClimateState.ModuleTempMax == 99.0 {
		t.Fatal("carried value should be independent copy")
	}
}

func fp(v float64) *float64 { return &v }
func ip(v int) *int         { return &v }
