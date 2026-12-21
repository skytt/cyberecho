package model

import "testing"

func TestIsLfpBattery(t *testing.T) {
	tests := []struct {
		name  string
		vin   string
		model string
		want  bool
	}{
		// VIN digit 7 == 'F' → LFP regardless of factory/model
		{"explicit F, Shanghai M3", "LRW3E7FA8NC000001", "3", true},
		{"explicit F, Austin MY", "7SAYGDFA5NF000001", "Y", true},
		{"explicit F, Fremont M3", "5YJ3E1FA9NF000001", "3", true},

		// Shanghai (digit 11 == 'C') + single motor + M3/Y → LFP
		{"Shanghai single-motor M3, digit7=E", "LRW3E7EA1NC000001", "3", true},
		{"Shanghai single-motor MY, digit7=E", "LRW3G7ED1NC000001", "Y", true},
		{"Shanghai single-motor M3, hairpin J", "LRW3E7EJ1NC000001", "3", true},

		// Shanghai dual-motor → NOT LFP
		{"Shanghai dual-motor M3", "LRW3E7EB1NC000001", "3", false},
		{"Shanghai dual-motor MY perf", "LRW3G7EC1NC000001", "Y", false},

		// Austin (digit 11 == 'A') + single motor + M3/Y + year >= N (2022)
		{"Austin single-motor M3 2022", "5YJ3E1EA1NA000001", "3", true},
		{"Austin single-motor MY 2023", "7SAYGDEA1PA000001", "Y", true},

		// Austin + single motor + M3/Y + year < N (2022) → NOT LFP
		{"Austin single-motor M3 2021", "5YJ3E1EA1MA000001", "3", false},

		// Austin dual-motor → NOT LFP
		{"Austin dual-motor MY 2023", "7SAYGDEB1PA000001", "Y", false},

		// Fremont/Berlin without F → NOT LFP
		{"Fremont single-motor M3", "5YJ3E1EA1NF000001", "3", false},
		{"Berlin single-motor MY", "XP7YGDEA1NB000001", "Y", false},

		// Model S/X → NOT LFP even with single motor
		{"Shanghai single-motor MS", "LRW1A7EA1NC000001", "S", false},

		// Short VIN → safe false
		{"short VIN", "LRW3E7", "3", false},
		{"empty VIN", "", "3", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := &Car{VIN: tt.vin, Model: tt.model}
			if got := c.IsLfpBattery(); got != tt.want {
				t.Errorf("Car{VIN=%q, Model=%q}.IsLfpBattery() = %v, want %v",
					tt.vin, tt.model, got, tt.want)
			}
		})
	}
}
