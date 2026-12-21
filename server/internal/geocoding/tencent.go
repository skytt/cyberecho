package geocoding

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

type Tencent struct {
	key    string
	client *http.Client
}

func NewTencent(key string) *Tencent {
	return &Tencent{
		key:    key,
		client: &http.Client{Timeout: 5 * time.Second},
	}
}

type tencentResponse struct {
	Status  int           `json:"status"`
	Message string        `json:"message"`
	Result  tencentResult `json:"result"`
}

type tencentResult struct {
	Address          string            `json:"address"`
	FormattedAddrs   *tencentFormatted `json:"formatted_addresses"`
	AddressComponent tencentAddrComp   `json:"address_component"`
	AddressReference tencentAddrRef    `json:"address_reference"`
}

type tencentFormatted struct {
	Recommend string `json:"recommend"`
}

type tencentAddrComp struct {
	Nation       string `json:"nation"`
	Province     string `json:"province"`
	City         string `json:"city"`
	District     string `json:"district"`
	Street       string `json:"street"`
	StreetNumber string `json:"street_number"`
}

type tencentAddrRef struct {
	Town tencentRefItem `json:"town"`
}

type tencentRefItem struct {
	Title string `json:"title"`
}

func (t *Tencent) ReverseGeocode(ctx context.Context, lat, lng float64) (*Address, error) {
	gcjLat, gcjLng := WGS84toGCJ02(lat, lng)
	url := fmt.Sprintf(
		"https://apis.map.qq.com/ws/geocoder/v1/?location=%.6f,%.6f&key=%s",
		gcjLat, gcjLng, t.key,
	)

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}

	resp, err := t.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("tencent request failed: %w", err)
	}
	defer resp.Body.Close()

	var result tencentResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("tencent decode failed: %w", err)
	}
	if result.Status != 0 {
		return nil, fmt.Errorf("tencent error: %s", result.Message)
	}

	ac := result.Result.AddressComponent
	displayName := result.Result.Address
	if result.Result.FormattedAddrs != nil && result.Result.FormattedAddrs.Recommend != "" {
		displayName = result.Result.FormattedAddrs.Recommend
	}

	return &Address{
		DisplayName: displayName,
		Name:        result.Result.AddressReference.Town.Title,
		HouseNumber: ac.StreetNumber,
		Road:        ac.Street,
		City:        ac.City,
		County:      ac.District,
		State:       ac.Province,
		Country:     ac.Nation,
	}, nil
}
