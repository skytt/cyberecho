package tesla

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/teslamotors/vehicle-command/pkg/protocol"
	"github.com/teslamotors/vehicle-command/pkg/sign"
)

const fleetAPIScope = "openid offline_access user_data vehicle_device_data vehicle_location vehicle_cmds"

// FleetAPI implements Tesla Fleet OAuth + REST APIs.
type FleetAPI struct {
	authHost     string
	apiHost      string
	token        string
	clientID     string
	clientSecret string
	audience     string
	privateKey   protocol.ECDHPrivateKey
	httpClient   *http.Client
	logger       *slog.Logger
}

type FleetTelemetryFieldConfig struct {
	IntervalSeconds int      `json:"interval_seconds"`
	MinimumDelta    *float64 `json:"minimum_delta,omitempty"`
}

type FleetTelemetryReceiverConfig struct {
	Host   string
	Port   int
	CA     string
	Fields map[string]FleetTelemetryFieldConfig
}

type FleetTelemetryConfigRequest struct {
	VINs   []string
	Config FleetTelemetryReceiverConfig
}

type FleetTelemetryConfigResult struct {
	ConfiguredVehicles []string
	SkippedVehicles    map[string][]string
}

type FleetAPIOption func(*FleetAPI)

func WithFleetHTTPClient(c *http.Client) FleetAPIOption {
	return func(f *FleetAPI) { f.httpClient = c }
}

func WithFleetLogger(l *slog.Logger) FleetAPIOption {
	return func(f *FleetAPI) { f.logger = l }
}

func WithFleetPrivateKey(key protocol.ECDHPrivateKey) FleetAPIOption {
	return func(f *FleetAPI) { f.privateKey = key }
}

func NewFleetAPI(authHost, apiHost, accessToken string, cfg FleetRegionConfig, opts ...FleetAPIOption) *FleetAPI {
	f := &FleetAPI{
		authHost:     strings.TrimRight(authHost, "/"),
		apiHost:      strings.TrimRight(apiHost, "/"),
		token:        accessToken,
		clientID:     strings.TrimSpace(cfg.ClientID),
		clientSecret: strings.TrimSpace(cfg.ClientSecret),
		audience:     strings.TrimSpace(cfg.Audience),
		httpClient:   &http.Client{Timeout: 30 * time.Second},
		logger:       slog.Default(),
	}
	for _, opt := range opts {
		opt(f)
	}
	return f
}

func (f *FleetAPI) SetToken(token string) {
	f.token = token
}

func (f *FleetAPI) AuthorizationURL(redirectURI, state, codeVerifier string) string {
	query := url.Values{
		"client_id":             {f.clientID},
		"code_challenge":        {pkceCodeChallenge(codeVerifier)},
		"code_challenge_method": {"S256"},
		"redirect_uri":          {redirectURI},
		"response_type":         {"code"},
		"scope":                 {fleetAPIScope},
		"state":                 {state},
	}
	if f.audience != "" {
		query.Set("audience", f.audience)
	}
	return f.authHost + "/authorize?" + query.Encode()
}

func (f *FleetAPI) ExchangeCode(ctx context.Context, code, redirectURI, codeVerifier string) (*AuthToken, error) {
	data := url.Values{
		"grant_type":    {"authorization_code"},
		"client_id":     {f.clientID},
		"client_secret": {f.clientSecret},
		"code":          {code},
		"redirect_uri":  {redirectURI},
		"code_verifier": {codeVerifier},
	}
	if f.audience != "" {
		data.Set("audience", f.audience)
	}
	return f.exchangeToken(ctx, data)
}

func (f *FleetAPI) RefreshToken(ctx context.Context, refreshToken string) (*AuthToken, error) {
	data := url.Values{
		"grant_type":    {"refresh_token"},
		"client_id":     {f.clientID},
		"client_secret": {f.clientSecret},
		"refresh_token": {refreshToken},
	}
	if f.audience != "" {
		data.Set("audience", f.audience)
	}
	return f.exchangeToken(ctx, data)
}

func (f *FleetAPI) ListVehicles(ctx context.Context) ([]Vehicle, error) {
	var resp struct {
		Response []vehicleResponse `json:"response"`
	}
	if err := f.get(ctx, "/api/1/vehicles", &resp); err != nil {
		return nil, err
	}

	vehicles := make([]Vehicle, 0, len(resp.Response))
	for _, raw := range resp.Response {
		vehicles = append(vehicles, raw.toVehicle())
	}
	return vehicles, nil
}

func (f *FleetAPI) GetVehicle(ctx context.Context, vid VehicleID) (*Vehicle, error) {
	vin, err := fleetVIN(vid)
	if err != nil {
		return nil, err
	}

	var resp struct {
		Response vehicleResponse `json:"response"`
	}
	if err := f.get(ctx, fmt.Sprintf("/api/1/vehicles/%s", vin), &resp); err != nil {
		return nil, err
	}
	v := resp.Response.toVehicle()
	if v.VIN == "" {
		v.VIN = vid.VIN
	}
	return &v, nil
}

func (f *FleetAPI) GetVehicleData(ctx context.Context, vid VehicleID) (*VehicleData, error) {
	vin, err := fleetVIN(vid)
	if err != nil {
		return nil, err
	}

	path := fmt.Sprintf("/api/1/vehicles/%s/vehicle_data?endpoints=%s", vin,
		url.QueryEscape("charge_state;climate_state;closures_state;drive_state;gui_settings;location_data;vehicle_config;vehicle_state;vehicle_data_combo"))

	var resp struct {
		Response json.RawMessage `json:"response"`
	}
	if err := f.get(ctx, path, &resp); err != nil {
		return nil, err
	}

	var raw map[string]json.RawMessage
	if err := json.Unmarshal(resp.Response, &raw); err != nil {
		return nil, fmt.Errorf("decode vehicle_data: %w", err)
	}

	vd := &VehicleData{}
	var vr vehicleResponse
	if err := json.Unmarshal(resp.Response, &vr); err == nil {
		vd.Vehicle = vr.toVehicle()
		if vd.VIN == "" {
			vd.VIN = vid.VIN
		}
	}

	if d, ok := raw["charge_state"]; ok {
		vd.ChargeState = new(ChargeState)
		_ = json.Unmarshal(d, vd.ChargeState)
	}
	if d, ok := raw["climate_state"]; ok {
		vd.ClimateState = new(ClimateState)
		_ = json.Unmarshal(d, vd.ClimateState)
	}
	if d, ok := raw["drive_state"]; ok {
		vd.DriveState = new(DriveState)
		_ = json.Unmarshal(d, vd.DriveState)
	}
	if d, ok := raw["vehicle_config"]; ok {
		vd.VehicleConfig = new(VehicleConfig)
		_ = json.Unmarshal(d, vd.VehicleConfig)
	}
	if d, ok := raw["vehicle_state"]; ok {
		vd.VehicleState = new(VehicleState)
		_ = json.Unmarshal(d, vd.VehicleState)
	}

	return vd, nil
}

func (f *FleetAPI) WakeUp(ctx context.Context, vid VehicleID) error {
	vin, err := fleetVIN(vid)
	if err != nil {
		return err
	}
	return f.post(ctx, fmt.Sprintf("/api/1/vehicles/%s/wake_up", vin), nil)
}

func (f *FleetAPI) ConfigureTelemetry(ctx context.Context, req FleetTelemetryConfigRequest) (*FleetTelemetryConfigResult, error) {
	if f.privateKey != nil {
		f.logger.Info("configuring fleet telemetry via JWS", "vins", req.VINs, "fields_count", len(req.Config.Fields))
		return f.configureTelemetryJWS(ctx, req)
	}
	f.logger.Warn("configuring fleet telemetry via legacy (no private key)", "vins", req.VINs)
	return f.configureTelemetryLegacy(ctx, req)
}

func (f *FleetAPI) StreamVehicle(_ context.Context, _ VehicleID, _ chan<- StreamData) error {
	return ErrStreamingNotSupported
}

// configureTelemetryJWS signs the config with the partner private key and
// sends it to the fleet_telemetry_config_jws endpoint.
// The JWS signs ONLY the config section (hostname/port/ca/fields at top level),
// matching the Tesla proxy's behavior. VINs are sent outside the JWS.
func (f *FleetAPI) configureTelemetryJWS(ctx context.Context, req FleetTelemetryConfigRequest) (*FleetTelemetryConfigResult, error) {
	claims, err := telemetryConfigOnlyClaims(req.Config, "hostname")
	if err != nil {
		return nil, err
	}
	token, err := signMessageForFleet(f.privateKey, telemetryJWSApp, claims)
	if err != nil {
		token2, retryErr := f.retryJWSConfigOnly(req.Config, "host")
		if retryErr == nil {
			return f.sendJWS(ctx, req.VINs, token2)
		}
		return nil, fmt.Errorf("sign fleet telemetry config: %w", err)
	}
	result, err := f.sendJWS(ctx, req.VINs, token)
	if err == nil || !isTelemetryConfigValidationError(err) {
		return result, err
	}
	token2, err2 := f.retryJWSConfigOnly(req.Config, "host")
	if err2 != nil {
		return nil, err
	}
	return f.sendJWS(ctx, req.VINs, token2)
}

const telemetryJWSApp = "TelemetryClient"

// jwsSignMu serializes calls to sign.SignMessageForFleet because
// vehicle-command's internal/schnorr uses a package-level saferith.Modulus
// whose underlying limbs slice is mutated in-place by saferith.CmpMod.
var jwsSignMu sync.Mutex

func signMessageForFleet(key protocol.ECDHPrivateKey, app string, claims jwt.MapClaims) (string, error) {
	jwsSignMu.Lock()
	defer jwsSignMu.Unlock()
	return sign.SignMessageForFleet(key, app, claims)
}

func (f *FleetAPI) retryJWSConfigOnly(cfg FleetTelemetryReceiverConfig, hostField string) (string, error) {
	claims, err := telemetryConfigOnlyClaims(cfg, hostField)
	if err != nil {
		return "", err
	}
	return signMessageForFleet(f.privateKey, telemetryJWSApp, claims)
}

func (f *FleetAPI) sendJWS(ctx context.Context, vins []string, jwsToken string) (*FleetTelemetryConfigResult, error) {
	payload, err := json.Marshal(map[string]any{
		"vins":  vins,
		"token": jwsToken,
	})
	if err != nil {
		return nil, fmt.Errorf("marshal jws payload: %w", err)
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost,
		f.apiHost+"/api/1/vehicles/fleet_telemetry_config_jws", bytes.NewReader(payload))
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	httpReq.Header.Set("Authorization", "Bearer "+f.token)
	httpReq.Header.Set("Accept", "application/json")
	httpReq.Header.Set("Content-Type", "application/json")

	return f.doTelemetryConfigRequest(httpReq)
}

// configureTelemetryLegacy calls fleet_telemetry_config directly (for CSR-registered apps).
func (f *FleetAPI) configureTelemetryLegacy(ctx context.Context, req FleetTelemetryConfigRequest) (*FleetTelemetryConfigResult, error) {
	payload, err := marshalFleetTelemetryConfigRequest(req, "host")
	if err != nil {
		return nil, err
	}
	result, err := f.sendTelemetryConfig(ctx, payload)
	if err == nil || !isTelemetryConfigValidationError(err) {
		return result, err
	}
	payload, err = marshalFleetTelemetryConfigRequest(req, "hostname")
	if err != nil {
		return nil, err
	}
	return f.sendTelemetryConfig(ctx, payload)
}

func (f *FleetAPI) sendTelemetryConfig(ctx context.Context, payload []byte) (*FleetTelemetryConfigResult, error) {
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost,
		f.apiHost+"/api/1/vehicles/fleet_telemetry_config", bytes.NewReader(payload))
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	httpReq.Header.Set("Authorization", "Bearer "+f.token)
	httpReq.Header.Set("Accept", "application/json")
	httpReq.Header.Set("Content-Type", "application/json")

	return f.doTelemetryConfigRequest(httpReq)
}

func (f *FleetAPI) doTelemetryConfigRequest(req *http.Request) (*FleetTelemetryConfigResult, error) {
	resp, err := f.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("request %s: %w", req.URL.Path, err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read configure telemetry response: %w", err)
	}

	switch resp.StatusCode {
	case http.StatusOK, http.StatusCreated, http.StatusAccepted, http.StatusNoContent:
		return decodeFleetTelemetryConfigResult(body)
	case http.StatusUnauthorized:
		return nil, ErrUnauthorized
	case http.StatusNotFound:
		return nil, ErrVehicleNotFound
	case http.StatusRequestTimeout, http.StatusGatewayTimeout:
		return nil, ErrVehicleUnavailable
	case http.StatusTooManyRequests:
		raw := resp.Header.Get("Retry-After")
		d, _ := time.ParseDuration(raw + "s")
		return nil, &RateLimitedError{RetryAfter: d, Raw: raw}
	default:
		return nil, &APIError{StatusCode: resp.StatusCode, Body: string(body)}
	}
}

// telemetryConfigOnlyClaims builds JWT claims from ONLY the config section
// (hostname/port/ca/fields at top level), matching the Tesla proxy behavior.
func telemetryConfigOnlyClaims(cfg FleetTelemetryReceiverConfig, hostField string) (jwt.MapClaims, error) {
	if strings.TrimSpace(cfg.Host) == "" {
		return nil, fmt.Errorf("fleet telemetry host is empty")
	}
	if cfg.Port <= 0 {
		return nil, fmt.Errorf("fleet telemetry port is invalid")
	}
	if strings.TrimSpace(cfg.CA) == "" {
		return nil, fmt.Errorf("fleet telemetry ca is empty")
	}
	if len(cfg.Fields) == 0 {
		return nil, fmt.Errorf("fleet telemetry fields is empty")
	}
	if strings.TrimSpace(hostField) == "" {
		hostField = "hostname"
	}

	claims := jwt.MapClaims{
		hostField: cfg.Host,
		"port":    cfg.Port,
		"ca":      cfg.CA,
		"fields":  cfg.Fields,
	}
	return claims, nil
}

func marshalFleetTelemetryConfigRequest(req FleetTelemetryConfigRequest, hostField string) ([]byte, error) {
	vins := make([]string, 0, len(req.VINs))
	for _, vin := range req.VINs {
		vin = strings.TrimSpace(vin)
		if vin != "" {
			vins = append(vins, vin)
		}
	}
	if len(vins) == 0 {
		return nil, fmt.Errorf("fleet telemetry vins is empty")
	}
	if strings.TrimSpace(req.Config.Host) == "" {
		return nil, fmt.Errorf("fleet telemetry host is empty")
	}
	if req.Config.Port <= 0 {
		return nil, fmt.Errorf("fleet telemetry port is invalid")
	}
	if strings.TrimSpace(req.Config.CA) == "" {
		return nil, fmt.Errorf("fleet telemetry ca is empty")
	}
	if len(req.Config.Fields) == 0 {
		return nil, fmt.Errorf("fleet telemetry fields is empty")
	}
	if strings.TrimSpace(hostField) == "" {
		hostField = "host"
	}

	config := map[string]any{
		hostField: req.Config.Host,
		"port":    req.Config.Port,
		"ca":      req.Config.CA,
		"fields":  req.Config.Fields,
	}
	return json.Marshal(map[string]any{
		"vins":   vins,
		"config": config,
	})
}

func decodeFleetTelemetryConfigResult(body []byte) (*FleetTelemetryConfigResult, error) {
	if len(bytes.TrimSpace(body)) == 0 {
		return &FleetTelemetryConfigResult{}, nil
	}

	var resp struct {
		Response struct {
			ConfiguredVehicles []string            `json:"configured_vehicles"`
			SkippedVehicles    map[string][]string `json:"skipped_vehicles"`
		} `json:"response"`
		Error            *string `json:"error"`
		ErrorDescription *string `json:"error_description"`
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, fmt.Errorf("decode configure telemetry response: %w", err)
	}
	if msg := firstFleetTelemetryError(resp.ErrorDescription, resp.Error); msg != "" {
		return nil, fmt.Errorf("configure telemetry failed: %s", msg)
	}
	return &FleetTelemetryConfigResult{
		ConfiguredVehicles: resp.Response.ConfiguredVehicles,
		SkippedVehicles:    resp.Response.SkippedVehicles,
	}, nil
}

func isTelemetryConfigValidationError(err error) bool {
	var apiErr *APIError
	return errors.As(err, &apiErr) && (apiErr.StatusCode == http.StatusBadRequest || apiErr.StatusCode == http.StatusUnprocessableEntity)
}

func firstFleetTelemetryError(values ...*string) string {
	for _, value := range values {
		if value != nil && strings.TrimSpace(*value) != "" {
			return strings.TrimSpace(*value)
		}
	}
	return ""
}

func (f *FleetAPI) exchangeToken(ctx context.Context, data url.Values) (*AuthToken, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, f.authHost+"/token", strings.NewReader(data.Encode()))
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := f.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("request token: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusUnauthorized {
		return nil, ErrUnauthorized
	}
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, &APIError{StatusCode: resp.StatusCode, Body: string(body)}
	}

	var result struct {
		AccessToken  string `json:"access_token"`
		RefreshToken string `json:"refresh_token"`
		ExpiresIn    int    `json:"expires_in"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("decode response: %w", err)
	}

	return &AuthToken{
		AccessToken:  result.AccessToken,
		RefreshToken: result.RefreshToken,
		ExpiresIn:    result.ExpiresIn,
		ExpiresAt:    time.Now().Add(time.Duration(result.ExpiresIn) * time.Second),
	}, nil
}

func (f *FleetAPI) get(ctx context.Context, path string, result any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, f.apiHost+path, nil)
	if err != nil {
		return fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+f.token)
	req.Header.Set("Accept", "application/json")

	resp, err := f.httpClient.Do(req)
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

func (f *FleetAPI) post(ctx context.Context, path string, body io.Reader) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, f.apiHost+path, body)
	if err != nil {
		return fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+f.token)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := f.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("request %s: %w", path, err)
	}
	defer resp.Body.Close()

	switch resp.StatusCode {
	case http.StatusOK, http.StatusCreated, http.StatusAccepted, http.StatusNoContent:
		return nil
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
		payload, _ := io.ReadAll(resp.Body)
		return &APIError{StatusCode: resp.StatusCode, Body: string(payload)}
	}
}

func fleetVIN(vid VehicleID) (string, error) {
	vin := strings.TrimSpace(vid.VIN)
	if vin == "" {
		return "", fmt.Errorf("fleet vehicle vin is empty")
	}
	return url.PathEscape(vin), nil
}
