package service

import (
	"testing"

	"github.com/skytt/cyberecho/server/internal/tesla"
)

func TestParseFleetTelemetryReceiver(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name     string
		baseURL  string
		wantHost string
		wantPort int
	}{
		{name: "https default", baseURL: "https://telemetry.example.com", wantHost: "telemetry.example.com", wantPort: 443},
		{name: "explicit port", baseURL: "https://telemetry.example.com:8443/base", wantHost: "telemetry.example.com", wantPort: 8443},
		{name: "http default", baseURL: "http://telemetry.example.com", wantHost: "telemetry.example.com", wantPort: 80},
	}

	for _, tc := range cases {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			host, port, err := parseFleetTelemetryReceiver(tc.baseURL)
			if err != nil {
				t.Fatalf("parseFleetTelemetryReceiver() error = %v", err)
			}
			if host != tc.wantHost || port != tc.wantPort {
				t.Fatalf("parseFleetTelemetryReceiver() = (%q, %d), want (%q, %d)", host, port, tc.wantHost, tc.wantPort)
			}
		})
	}
}

func TestFleetTelemetrySkippedReason(t *testing.T) {
	t.Parallel()

	result := &tesla.FleetTelemetryConfigResult{
		ConfiguredVehicles: []string{"5YJ3E1EA7JF000000"},
		SkippedVehicles: map[string][]string{
			"missing_key": {"5YJ3E1EA7JF000001"},
		},
	}
	if got := fleetTelemetrySkippedReason(result, "5YJ3E1EA7JF000000"); got != "" {
		t.Fatalf("configured vin reason = %q, want empty", got)
	}
	if got := fleetTelemetrySkippedReason(result, "5YJ3E1EA7JF000001"); got != "missing_key" {
		t.Fatalf("skipped vin reason = %q, want %q", got, "missing_key")
	}
}
