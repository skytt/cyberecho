package tesla

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/gorilla/websocket"
)

// OwnerAPI implements API using the legacy Tesla Owner API.
type OwnerAPI struct {
	authHost   string // e.g. https://auth.tesla.cn/oauth2/v3
	apiHost    string // e.g. https://owner-api.vn.cloud.tesla.cn
	wssHost    string // e.g. wss://streaming.vn.cloud.tesla.cn
	token      string
	httpClient *http.Client
	logger     *slog.Logger
}

type OwnerAPIOption func(*OwnerAPI)

func WithHTTPClient(c *http.Client) OwnerAPIOption {
	return func(o *OwnerAPI) { o.httpClient = c }
}

func WithLogger(l *slog.Logger) OwnerAPIOption {
	return func(o *OwnerAPI) { o.logger = l }
}

func NewOwnerAPI(authHost, apiHost, wssHost, accessToken string, opts ...OwnerAPIOption) *OwnerAPI {
	o := &OwnerAPI{
		authHost:   authHost,
		apiHost:    apiHost,
		wssHost:    wssHost,
		token:      accessToken,
		httpClient: &http.Client{Timeout: 30 * time.Second},
		logger:     slog.Default(),
	}
	for _, opt := range opts {
		opt(o)
	}
	return o
}

func (o *OwnerAPI) SetToken(token string) {
	o.token = token
}

// RefreshToken exchanges a refresh_token for a new token pair.
func (o *OwnerAPI) RefreshToken(ctx context.Context, refreshToken string) (*AuthToken, error) {
	data := url.Values{
		"grant_type":    {"refresh_token"},
		"scope":         {ownerAPIScope},
		"client_id":     {ownerAPIClientID},
		"refresh_token": {refreshToken},
	}
	return o.exchangeToken(ctx, data)
}

// ListVehicles returns all vehicles under the authenticated account.
func (o *OwnerAPI) ListVehicles(ctx context.Context) ([]Vehicle, error) {
	var resp struct {
		Response []json.RawMessage `json:"response"`
	}
	if err := o.get(ctx, "/api/1/products", &resp); err != nil {
		return nil, err
	}

	var vehicles []Vehicle
	for _, raw := range resp.Response {
		var probe struct {
			VehicleID *int64 `json:"vehicle_id"`
		}
		if err := json.Unmarshal(raw, &probe); err != nil || probe.VehicleID == nil {
			continue // skip non-vehicle products (powerwalls, etc.)
		}
		var v vehicleResponse
		if err := json.Unmarshal(raw, &v); err != nil {
			continue
		}
		vehicles = append(vehicles, v.toVehicle())
	}
	return vehicles, nil
}

// GetVehicle returns basic vehicle info.
func (o *OwnerAPI) GetVehicle(ctx context.Context, vid VehicleID) (*Vehicle, error) {
	var resp struct {
		Response vehicleResponse `json:"response"`
	}
	if err := o.get(ctx, fmt.Sprintf("/api/1/vehicles/%d", vid.ID), &resp); err != nil {
		return nil, err
	}
	v := resp.Response.toVehicle()
	return &v, nil
}

// GetVehicleData returns full vehicle state.
func (o *OwnerAPI) GetVehicleData(ctx context.Context, vid VehicleID) (*VehicleData, error) {
	path := fmt.Sprintf("/api/1/vehicles/%d/vehicle_data?endpoints=%s", vid.ID,
		url.QueryEscape("charge_state;climate_state;closures_state;drive_state;gui_settings;location_data;vehicle_config;vehicle_state;vehicle_data_combo"))

	var resp struct {
		Response json.RawMessage `json:"response"`
	}
	if err := o.get(ctx, path, &resp); err != nil {
		return nil, err
	}

	var raw map[string]json.RawMessage
	if err := json.Unmarshal(resp.Response, &raw); err != nil {
		return nil, fmt.Errorf("decode vehicle_data: %w", err)
	}

	vd := &VehicleData{}

	// Base vehicle fields
	var vr vehicleResponse
	if err := json.Unmarshal(resp.Response, &vr); err == nil {
		vd.Vehicle = vr.toVehicle()
	}

	if d, ok := raw["charge_state"]; ok {
		vd.ChargeState = new(ChargeState)
		json.Unmarshal(d, vd.ChargeState)
	}
	if d, ok := raw["climate_state"]; ok {
		vd.ClimateState = new(ClimateState)
		json.Unmarshal(d, vd.ClimateState)
	}
	if d, ok := raw["drive_state"]; ok {
		vd.DriveState = new(DriveState)
		json.Unmarshal(d, vd.DriveState)
	}
	if d, ok := raw["vehicle_config"]; ok {
		vd.VehicleConfig = new(VehicleConfig)
		json.Unmarshal(d, vd.VehicleConfig)
	}
	if d, ok := raw["vehicle_state"]; ok {
		vd.VehicleState = new(VehicleState)
		json.Unmarshal(d, vd.VehicleState)
	}

	return vd, nil
}

// WakeUp is a no-op for Owner API — GetVehicleData implicitly wakes the vehicle.
func (o *OwnerAPI) WakeUp(_ context.Context, _ VehicleID) error {
	return nil
}

// StreamVehicle opens a streaming WebSocket connection.
// Blocks until ctx is cancelled or an unrecoverable error occurs.
func (o *OwnerAPI) StreamVehicle(ctx context.Context, vid VehicleID, ch chan<- StreamData) error {
	streamURL := o.wssHost + "/streaming/"

	dialer := websocket.Dialer{
		HandshakeTimeout: 15 * time.Second,
	}
	conn, _, err := dialer.DialContext(ctx, streamURL, nil)
	if err != nil {
		return fmt.Errorf("ws dial: %w", err)
	}
	defer conn.Close()

	tag := fmt.Sprintf("%d", vid.DeviceID)
	columns := "speed,odometer,soc,elevation,est_heading,est_lat,est_lng,power,shift_state,range,est_range,heading"
	subscribe := map[string]any{
		"msg_type": "data:subscribe_oauth",
		"token":    o.token,
		"value":    columns,
		"tag":      tag,
	}
	o.logger.Debug("try to auth streaming", "streamURL", streamURL, "token", o.token, "subscribe data", subscribe)
	if err := conn.WriteJSON(subscribe); err != nil {
		return fmt.Errorf("ws subscribe: %w", err)
	}

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		default:
		}

		var msg map[string]any
		if err := conn.ReadJSON(&msg); err != nil {
			return fmt.Errorf("ws read: %w", err)
		}
		o.logger.Debug("msg from streaming", "msg", msg)

		msgType, _ := msg["msg_type"].(string)
		msgTag, _ := msg["tag"].(string)

		switch {
		case msgType == "control:hello":
			o.logger.Info("stream connected")
		case msgType == "data:update" && msgTag == tag:
			value, _ := msg["value"].(string)
			if sd, err := parseStreamData(value); err == nil {
				ch <- sd
			}
		case msgType == "data:error":
			errType, _ := msg["error_type"].(string)
			switch errType {
			case "vehicle_disconnected":
				return ErrVehicleDisconnected
			case "vehicle_error":
				val, _ := msg["value"].(string)
				if val == "Vehicle is offline" {
					return ErrVehicleOffline
				}
			case "client_error":
				val, _ := msg["value"].(string)
				if strings.Contains(val, "Can't validate token") {
					return ErrTokenExpired
				}
				return &APIError{StatusCode: 0, Body: val}
			}
		}
	}
}

// --- internal helpers ---

func (o *OwnerAPI) get(ctx context.Context, path string, result any) error {
	req, err := http.NewRequestWithContext(ctx, "GET", o.apiHost+path, nil)
	if err != nil {
		return fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+o.token)
	req.Header.Set("Accept", "application/json")

	resp, err := o.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("request %s: %w", path, err)
	}
	defer resp.Body.Close()

	switch resp.StatusCode {
	case http.StatusOK:
		return json.NewDecoder(resp.Body).Decode(result)
	case http.StatusUnauthorized:
		return ErrUnauthorized
	case http.StatusNotFound:
		return ErrVehicleNotFound
	case http.StatusRequestTimeout, http.StatusGatewayTimeout:
		return ErrVehicleUnavailable
	case http.StatusTooManyRequests:
		raw := resp.Header.Get("Retry-After")
		d, _ := time.ParseDuration(raw + "s")
		return &RateLimitedError{RetryAfter: d, Raw: raw}
	default:
		body, _ := io.ReadAll(resp.Body)
		return &APIError{StatusCode: resp.StatusCode, Body: string(body)}
	}
}

type vehicleResponse struct {
	ID          int64  `json:"id"`
	VehicleID   int64  `json:"vehicle_id"`
	VIN         string `json:"vin"`
	DisplayName string `json:"display_name"`
	State       string `json:"state"`
	OptionCodes string `json:"option_codes"`
	InService   bool   `json:"in_service"`
}

func (vr vehicleResponse) toVehicle() Vehicle {
	state := vr.State
	if state == "" {
		state = "unknown"
	}
	return Vehicle{
		ID:          vr.ID,
		VehicleID:   vr.VehicleID,
		VIN:         vr.VIN,
		DisplayName: vr.DisplayName,
		State:       state,
		OptionCodes: vr.OptionCodes,
		InService:   vr.InService,
	}
}

func parseStreamData(csv string) (StreamData, error) {
	fields := strings.Split(csv, ",")
	if len(fields) < 13 {
		return StreamData{}, fmt.Errorf("invalid stream data: expected 13 fields, got %d", len(fields))
	}

	sd := StreamData{}
	if v, err := parseInt64(fields[0]); err == nil {
		sd.Time = time.UnixMilli(v)
	}
	sd.Speed = parseIntPtr(fields[1])
	sd.Odometer = parseFloatPtr(fields[2])
	sd.SOC = parseIntPtr(fields[3])
	sd.Elevation = parseIntPtr(fields[4])
	sd.EstHeading = parseIntPtr(fields[5])
	sd.EstLat = parseFloatPtr(fields[6])
	sd.EstLng = parseFloatPtr(fields[7])
	sd.Power = parseIntPtr(fields[8])
	sd.ShiftState = parseStringPtr(fields[9])
	sd.Range = parseIntPtr(fields[10])
	sd.EstRange = parseIntPtr(fields[11])
	sd.Heading = parseIntPtr(fields[12])

	return sd, nil
}
