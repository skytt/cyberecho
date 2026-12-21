package geocoding

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"
)

type Amap struct {
	key    string
	client *http.Client
}

func NewAmap(key string) *Amap {
	return &Amap{
		key:    key,
		client: &http.Client{Timeout: 5 * time.Second},
	}
}

type amapResponse struct {
	Status    string        `json:"status"`
	Info      string        `json:"info"`
	Regeocode amapRegeocode `json:"regeocode"`
}

type amapRegeocode struct {
	FormattedAddress string       `json:"formatted_address"`
	AddressComponent amapAddrComp `json:"addressComponent"`
}

type amapAddrComp struct {
	Province      string        `json:"province"`
	City          any           `json:"city"` // 高德空值时返回 [] 而非 ""
	District      string        `json:"district"`
	Township      string        `json:"township"`
	Neighbourhood amapNbhd      `json:"neighborhood"`
	StreetNumber  amapStreetNum `json:"streetNumber"`
	Country       string        `json:"country"`
}

type amapNbhd struct {
	Name any `json:"name"` // 高德空值时返回 [] 而非 ""
}

type amapStreetNum struct {
	Street any `json:"street"` // 高德空值时返回 [] 而非 ""
	Number any `json:"number"`
}

func (a *Amap) ReverseGeocode(ctx context.Context, lat, lng float64) (*Address, error) {
	gcjLat, gcjLng := WGS84toGCJ02(lat, lng)
	url := fmt.Sprintf(
		"https://restapi.amap.com/v3/geocode/regeo?location=%.6f,%.6f&key=%s&extensions=base",
		gcjLng, gcjLat, a.key,
	)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}

	resp, err := a.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("amap request failed: %w", err)
	}
	defer resp.Body.Close()

	var result amapResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("amap decode failed: %w", err)
	}
	if result.Status != "1" {
		return nil, fmt.Errorf("amap error: %s", result.Info)
	}

	ac := result.Regeocode.AddressComponent
	city := stringFromAny(ac.City)
	displayName := strings.TrimPrefix(result.Regeocode.FormattedAddress, ac.Province)
	displayName = strings.TrimPrefix(displayName, city)

	return &Address{
		DisplayName:   displayName,
		Name:          stringFromAny(ac.Neighbourhood.Name),
		HouseNumber:   stringFromAny(ac.StreetNumber.Number),
		Road:          stringFromAny(ac.StreetNumber.Street),
		Neighbourhood: ac.Township,
		City:          city,
		County:        ac.District,
		State:         ac.Province,
		Country:       ac.Country,
	}, nil
}

// stringFromAny extracts a string from an any-typed field. 高德 returns []
// instead of "" for empty values across city, neighborhood, streetNumber, etc.
func stringFromAny(v any) string {
	switch val := v.(type) {
	case string:
		return val
	default:
		return ""
	}
}
