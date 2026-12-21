package geocoding

import (
	"context"
	"fmt"
	"log/slog"
	"math"

	"github.com/skytt/cyberecho/server/internal/model"
)

// Address holds the result of a reverse geocode lookup.
type Address struct {
	DisplayName   string
	Name          string // POI or road name
	HouseNumber   string
	Road          string
	Neighbourhood string
	City          string
	County        string
	Postcode      string
	State         string
	StateDistrict string
	Country       string
}

// ToModel converts a geocoding Address to a model.Address, pairing it with
// the original WGS84 coordinates.
func (a *Address) ToModel(lat, lng float64) *model.Address {
	return &model.Address{
		DisplayName:   strPtr(a.DisplayName),
		Latitude:      lat,
		Longitude:     lng,
		Name:          strPtr(a.Name),
		HouseNumber:   strPtr(a.HouseNumber),
		Road:          strPtr(a.Road),
		Neighbourhood: strPtr(a.Neighbourhood),
		City:          strPtr(a.City),
		County:        strPtr(a.County),
		Postcode:      strPtr(a.Postcode),
		State:         strPtr(a.State),
		StateDistrict: strPtr(a.StateDistrict),
		Country:       strPtr(a.Country),
	}
}

func strPtr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// Geocoder converts WGS84 coordinates to a human-readable address.
type Geocoder interface {
	ReverseGeocode(ctx context.Context, lat, lng float64) (*Address, error)
}

// BuildGeocoder creates a geocoder with Amap as primary and Tencent as
// fallback. Returns nil if no keys are provided.
func BuildGeocoder(amapKey, tencentKey string, log *slog.Logger) Geocoder {
	var primary, secondary Geocoder

	if tencentKey != "" {
		primary = NewTencent(tencentKey)
		log.Info("geocoding: tencent enabled")
	}
	if amapKey != "" {
		if primary == nil {
			primary = NewAmap(amapKey)
			log.Info("geocoding: amap enabled (primary)")
		} else {
			secondary = NewAmap(amapKey)
			log.Info("geocoding: amap enabled (fallback)")
		}
	}

	if primary == nil {
		log.Warn("geocoding: no API keys configured, address resolution disabled")
		return nil
	}
	if secondary != nil {
		return NewFallbackGeocoder(primary, secondary, log)
	}
	return primary
}

// FallbackGeocoder tries the primary geocoder first, then the secondary.
type FallbackGeocoder struct {
	primary   Geocoder
	secondary Geocoder
	log       *slog.Logger
}

func NewFallbackGeocoder(primary, secondary Geocoder, log *slog.Logger) *FallbackGeocoder {
	return &FallbackGeocoder{primary: primary, secondary: secondary, log: log}
}

func (f *FallbackGeocoder) ReverseGeocode(ctx context.Context, lat, lng float64) (*Address, error) {
	addr, err := f.primary.ReverseGeocode(ctx, lat, lng)
	if err == nil {
		return addr, nil
	}
	f.log.Warn("primary geocoder failed, trying secondary", "error", err)

	addr, err2 := f.secondary.ReverseGeocode(ctx, lat, lng)
	if err2 != nil {
		return nil, fmt.Errorf("both geocoders failed: primary=%w; secondary=%v", err, err2)
	}
	return addr, nil
}

// RoundCoord rounds a coordinate to 4 decimal places (~11m precision).
func RoundCoord(v float64) float64 {
	return math.Round(v*10000) / 10000
}

// IsNearZero returns true if both coordinates are near (0,0), indicating
// missing/invalid data.
func IsNearZero(lat, lng float64) bool {
	return math.Abs(lat) < 0.01 && math.Abs(lng) < 0.01
}
