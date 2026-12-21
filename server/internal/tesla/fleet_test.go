package tesla

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/teslamotors/vehicle-command/pkg/protocol"
	signPkg "github.com/teslamotors/vehicle-command/pkg/sign"
)

func TestFleetAPIAuthorizationURL(t *testing.T) {
	t.Parallel()

	api := NewFleetAPI("https://auth.tesla.com/oauth2/v3", "https://fleet-api.example.com", "", FleetRegionConfig{
		ClientID:     "fleet-client",
		ClientSecret: "fleet-secret",
		Audience:     "https://fleet-api.example.com",
	})

	rawURL := api.AuthorizationURL("https://app.example.com/oauth/tesla/callback", "state-123", "verifier-xyz")
	parsed, err := url.Parse(rawURL)
	if err != nil {
		t.Fatalf("parse authorize url: %v", err)
	}
	query := parsed.Query()

	if got, want := parsed.Path, "/oauth2/v3/authorize"; got != want {
		t.Fatalf("path = %q, want %q", got, want)
	}
	if got, want := query.Get("client_id"), "fleet-client"; got != want {
		t.Fatalf("client_id = %q, want %q", got, want)
	}
	if got, want := query.Get("audience"), "https://fleet-api.example.com"; got != want {
		t.Fatalf("audience = %q, want %q", got, want)
	}
	if got, want := query.Get("code_challenge"), pkceCodeChallenge("verifier-xyz"); got != want {
		t.Fatalf("code_challenge = %q, want %q", got, want)
	}
}

func TestFleetAPIExchangeCode(t *testing.T) {
	t.Parallel()

	var capturedForm url.Values
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil {
			t.Fatalf("parse form: %v", err)
		}
		capturedForm = r.PostForm
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"access_token":  "fleet-access",
			"refresh_token": "fleet-refresh",
			"expires_in":    7200,
		})
	}))
	defer server.Close()

	api := NewFleetAPI(server.URL, "https://fleet-api.example.com", "", FleetRegionConfig{
		ClientID:     "fleet-client",
		ClientSecret: "fleet-secret",
		Audience:     "fleet-audience",
	}, WithFleetHTTPClient(server.Client()))

	tok, err := api.ExchangeCode(context.Background(), "auth-code", "https://app.example.com/callback", "verifier")
	if err != nil {
		t.Fatalf("ExchangeCode returned error: %v", err)
	}

	if got, want := capturedForm.Get("grant_type"), "authorization_code"; got != want {
		t.Fatalf("grant_type = %q, want %q", got, want)
	}
	if got, want := capturedForm.Get("client_id"), "fleet-client"; got != want {
		t.Fatalf("client_id = %q, want %q", got, want)
	}
	if got, want := capturedForm.Get("client_secret"), "fleet-secret"; got != want {
		t.Fatalf("client_secret = %q, want %q", got, want)
	}
	if got, want := capturedForm.Get("audience"), "fleet-audience"; got != want {
		t.Fatalf("audience = %q, want %q", got, want)
	}
	if tok.AccessToken != "fleet-access" || tok.RefreshToken != "fleet-refresh" {
		t.Fatalf("unexpected token payload: %+v", tok)
	}
	if time.Until(tok.ExpiresAt) <= 0 {
		t.Fatalf("expires_at should be in the future: %v", tok.ExpiresAt)
	}
}

func TestFleetAPIConfigureTelemetry(t *testing.T) {
	t.Parallel()

	var payload map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got, want := r.URL.Path, "/api/1/vehicles/fleet_telemetry_config"; got != want {
			t.Fatalf("path = %q, want %q", got, want)
		}
		if got, want := r.Header.Get("Authorization"), "Bearer fleet-access"; got != want {
			t.Fatalf("authorization = %q, want %q", got, want)
		}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Fatalf("decode request body: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"response": map[string]any{
				"configured_vehicles": []string{"5YJ3E1EA7JF000000"},
				"skipped_vehicles":    map[string][]string{},
			},
		})
	}))
	defer server.Close()

	api := NewFleetAPI("https://auth.tesla.com/oauth2/v3", server.URL, "fleet-access", FleetRegionConfig{}, WithFleetHTTPClient(server.Client()))
	result, err := api.ConfigureTelemetry(context.Background(), FleetTelemetryConfigRequest{
		VINs: []string{"5YJ3E1EA7JF000000"},
		Config: FleetTelemetryReceiverConfig{
			Host: "telemetry.example.com",
			Port: 443,
			CA:   "-----BEGIN CERTIFICATE-----\nabc\n-----END CERTIFICATE-----\n",
			Fields: map[string]FleetTelemetryFieldConfig{
				"Location": {IntervalSeconds: 10},
			},
		},
	})
	if err != nil {
		t.Fatalf("ConfigureTelemetry returned error: %v", err)
	}
	if len(result.ConfiguredVehicles) != 1 || result.ConfiguredVehicles[0] != "5YJ3E1EA7JF000000" {
		t.Fatalf("unexpected configure result: %+v", result)
	}

	vins, ok := payload["vins"].([]any)
	if !ok || len(vins) != 1 || vins[0] != "5YJ3E1EA7JF000000" {
		t.Fatalf("unexpected vins payload: %#v", payload["vins"])
	}
	config, ok := payload["config"].(map[string]any)
	if !ok {
		t.Fatalf("unexpected config payload: %#v", payload["config"])
	}
	if got, want := config["host"], "telemetry.example.com"; got != want {
		t.Fatalf("config.host = %#v, want %q", got, want)
	}
	if got, want := int(config["port"].(float64)), 443; got != want {
		t.Fatalf("config.port = %d, want %d", got, want)
	}
	fields, ok := config["fields"].(map[string]any)
	if !ok {
		t.Fatalf("unexpected fields payload: %#v", config["fields"])
	}
	location, ok := fields["Location"].(map[string]any)
	if !ok {
		t.Fatalf("unexpected Location payload: %#v", fields["Location"])
	}
	if got, want := int(location["interval_seconds"].(float64)), 10; got != want {
		t.Fatalf("Location.interval_seconds = %d, want %d", got, want)
	}
}

func TestFleetAPIConfigureTelemetryJWS(t *testing.T) {
	t.Parallel()

	var receivedBody map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got, want := r.URL.Path, "/api/1/vehicles/fleet_telemetry_config_jws"; got != want {
			t.Fatalf("path = %q, want %q", got, want)
		}
		if err := json.NewDecoder(r.Body).Decode(&receivedBody); err != nil {
			t.Fatalf("decode body: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"response": map[string]any{
				"configured_vehicles": []string{"5YJ3E1EA7JF000000"},
			},
		})
	}))
	defer server.Close()

	ecKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	ecdhKey, err := ecKey.ECDH()
	if err != nil {
		t.Fatalf("convert to ecdh: %v", err)
	}
	privKey := protocol.UnmarshalECDHPrivateKey(ecdhKey.Bytes())

	api := NewFleetAPI("https://auth.tesla.com", server.URL, "fleet-access", FleetRegionConfig{},
		WithFleetHTTPClient(server.Client()),
		WithFleetPrivateKey(privKey),
	)
	result, err := api.ConfigureTelemetry(context.Background(), FleetTelemetryConfigRequest{
		VINs: []string{"5YJ3E1EA7JF000000"},
		Config: FleetTelemetryReceiverConfig{
			Host:   "telemetry.example.com",
			Port:   443,
			CA:     "-----BEGIN CERTIFICATE-----\nabc\n-----END CERTIFICATE-----\n",
			Fields: map[string]FleetTelemetryFieldConfig{"Location": {IntervalSeconds: 10}},
		},
	})
	if err != nil {
		t.Fatalf("ConfigureTelemetry JWS returned error: %v", err)
	}
	if len(result.ConfiguredVehicles) != 1 {
		t.Fatalf("unexpected result: %+v", result)
	}

	// Verify request body contains vins outside of token
	vins, ok := receivedBody["vins"].([]any)
	if !ok || len(vins) != 1 || vins[0] != "5YJ3E1EA7JF000000" {
		t.Fatalf("unexpected vins in request body: %v", receivedBody["vins"])
	}

	tokenStr, ok := receivedBody["token"].(string)
	if !ok || tokenStr == "" {
		t.Fatalf("missing token in request body")
	}
	parts := strings.Split(tokenStr, ".")
	if len(parts) != 3 {
		t.Fatalf("JWS token should have 3 parts, got %d", len(parts))
	}

	// Decode claims and verify config fields are at TOP level (not nested under "config")
	claimsJSON, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		t.Fatalf("decode claims: %v", err)
	}
	var claims map[string]any
	if err := json.Unmarshal(claimsJSON, &claims); err != nil {
		t.Fatalf("unmarshal claims: %v", err)
	}
	if _, hasConfig := claims["config"]; hasConfig {
		t.Fatal("JWS claims should NOT have nested 'config' key")
	}
	if _, hasVins := claims["vins"]; hasVins {
		t.Fatal("JWS claims should NOT contain 'vins' (vins go in request body)")
	}
	if claims["hostname"] != "telemetry.example.com" {
		t.Fatalf("claims.hostname = %v, want telemetry.example.com", claims["hostname"])
	}
	if claims["aud"] != "com.tesla.fleet.TelemetryClient" {
		t.Fatalf("claims.aud = %v, want com.tesla.fleet.TelemetryClient", claims["aud"])
	}
	fields, ok := claims["fields"].(map[string]any)
	if !ok || len(fields) == 0 {
		t.Fatalf("claims.fields should be non-empty map, got: %v", claims["fields"])
	}
}

// TestJWSFormatMatchesTeslaSpec verifies that the JWS token produced by
// sign.SignMessageForFleet matches the Tesla proxy's behavior:
//   - 3-part compact serialization (header.payload.signature)
//   - Header alg = "Tesla.SS256"
//   - Claims aud = "com.tesla.fleet.TelemetryClient" (matching proxy's app name)
//   - Claims iss = base64-encoded public key
//   - Config fields (hostname, port, ca, fields) at TOP level, NOT nested under "config"
//   - VINs are NOT in the JWS claims
func TestJWSFormatMatchesTeslaSpec(t *testing.T) {
	t.Parallel()

	ecKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	ecdhKey, err := ecKey.ECDH()
	if err != nil {
		t.Fatalf("ecdh: %v", err)
	}
	privKey := protocol.UnmarshalECDHPrivateKey(ecdhKey.Bytes())

	cfg := FleetTelemetryReceiverConfig{
		Host:   "telemetry.example.com",
		Port:   443,
		CA:     "-----BEGIN CERTIFICATE-----\ntest\n-----END CERTIFICATE-----\n",
		Fields: map[string]FleetTelemetryFieldConfig{"Soc": {IntervalSeconds: 30}},
	}

	claims, err := telemetryConfigOnlyClaims(cfg, "hostname")
	if err != nil {
		t.Fatalf("telemetryConfigOnlyClaims: %v", err)
	}

	token, err := signPkg.SignMessageForFleet(privKey, telemetryJWSApp, claims)
	if err != nil {
		t.Fatalf("SignMessageForFleet: %v", err)
	}

	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		t.Fatalf("JWS should have 3 parts, got %d", len(parts))
	}

	headerJSON, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		t.Fatalf("decode header: %v", err)
	}
	var header map[string]any
	if err := json.Unmarshal(headerJSON, &header); err != nil {
		t.Fatalf("unmarshal header: %v", err)
	}
	if got, want := header["alg"], "Tesla.SS256"; got != want {
		t.Fatalf("header.alg = %v, want %v", got, want)
	}

	claimsJSON, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		t.Fatalf("decode claims: %v", err)
	}
	var decoded map[string]any
	if err := json.Unmarshal(claimsJSON, &decoded); err != nil {
		t.Fatalf("unmarshal claims: %v", err)
	}

	// aud must match the Tesla proxy's app name
	if got, want := decoded["aud"], "com.tesla.fleet.TelemetryClient"; got != want {
		t.Fatalf("claims.aud = %v, want %v", got, want)
	}

	// iss = base64 public key (non-empty)
	iss, ok := decoded["iss"].(string)
	if !ok || iss == "" {
		t.Fatalf("claims.iss should be non-empty base64 string, got %v", decoded["iss"])
	}
	pubBytes, err := base64.StdEncoding.DecodeString(iss)
	if err != nil {
		t.Fatalf("decode iss as base64: %v", err)
	}
	if len(pubBytes) == 0 {
		t.Fatal("decoded public key bytes should not be empty")
	}

	// Config fields at TOP level, NOT nested under "config"
	if _, hasConfig := decoded["config"]; hasConfig {
		t.Fatal("claims should NOT have nested 'config' key")
	}
	if _, hasVins := decoded["vins"]; hasVins {
		t.Fatal("claims should NOT contain 'vins'")
	}
	if got := decoded["hostname"]; got != "telemetry.example.com" {
		t.Fatalf("hostname = %v, want telemetry.example.com", got)
	}
	if got := decoded["port"]; got != float64(443) {
		t.Fatalf("port = %v, want 443", got)
	}
	fields, ok := decoded["fields"].(map[string]any)
	if !ok || len(fields) == 0 {
		t.Fatalf("fields should be non-empty map, got: %v", decoded["fields"])
	}
	soc, ok := fields["Soc"].(map[string]any)
	if !ok {
		t.Fatalf("fields.Soc missing: %v", fields)
	}
	if got := int(soc["interval_seconds"].(float64)); got != 30 {
		t.Fatalf("Soc.interval_seconds = %d, want 30", got)
	}

	if parts[2] == "" {
		t.Fatal("signature part should not be empty")
	}

	t.Logf("JWS header: %s", headerJSON)
	t.Logf("JWS claims: %s", claimsJSON)
	t.Logf("JWS signature length: %d chars", len(parts[2]))
}

func TestDoTelemetryConfigRequestHTTPStatuses(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		statusCode int
		body       string
		headers    map[string]string
		checkError func(t *testing.T, err error)
	}{
		{
			name:       "401 unauthorized",
			statusCode: http.StatusUnauthorized,
			body:       `{"error":"unauthorized"}`,
			checkError: func(t *testing.T, err error) {
				if !errors.Is(err, ErrUnauthorized) {
					t.Fatalf("expected ErrUnauthorized, got %v", err)
				}
			},
		},
		{
			name:       "404 vehicle not found",
			statusCode: http.StatusNotFound,
			body:       `{"error":"not found"}`,
			checkError: func(t *testing.T, err error) {
				if !errors.Is(err, ErrVehicleNotFound) {
					t.Fatalf("expected ErrVehicleNotFound, got %v", err)
				}
			},
		},
		{
			name:       "408 request timeout",
			statusCode: http.StatusRequestTimeout,
			checkError: func(t *testing.T, err error) {
				if !errors.Is(err, ErrVehicleUnavailable) {
					t.Fatalf("expected ErrVehicleUnavailable, got %v", err)
				}
			},
		},
		{
			name:       "504 gateway timeout",
			statusCode: http.StatusGatewayTimeout,
			checkError: func(t *testing.T, err error) {
				if !errors.Is(err, ErrVehicleUnavailable) {
					t.Fatalf("expected ErrVehicleUnavailable, got %v", err)
				}
			},
		},
		{
			name:       "429 rate limited",
			statusCode: http.StatusTooManyRequests,
			headers:    map[string]string{"Retry-After": "30"},
			checkError: func(t *testing.T, err error) {
				var rle *RateLimitedError
				if !errors.As(err, &rle) {
					t.Fatalf("expected RateLimitedError, got %T: %v", err, err)
				}
				if rle.RetryAfter != 30*time.Second {
					t.Fatalf("retry after = %v, want 30s", rle.RetryAfter)
				}
			},
		},
		{
			name:       "500 server error",
			statusCode: http.StatusInternalServerError,
			body:       `{"error":"internal"}`,
			checkError: func(t *testing.T, err error) {
				var apiErr *APIError
				if !errors.As(err, &apiErr) {
					t.Fatalf("expected APIError, got %T: %v", err, err)
				}
				if apiErr.StatusCode != 500 {
					t.Fatalf("status = %d, want 500", apiErr.StatusCode)
				}
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				for k, v := range tc.headers {
					w.Header().Set(k, v)
				}
				w.WriteHeader(tc.statusCode)
				if tc.body != "" {
					_, _ = w.Write([]byte(tc.body))
				}
			}))
			defer server.Close()

			api := NewFleetAPI("https://auth.tesla.com", server.URL, "token", FleetRegionConfig{},
				WithFleetHTTPClient(server.Client()))
			_, err := api.ConfigureTelemetry(context.Background(), FleetTelemetryConfigRequest{
				VINs:   []string{"VIN001"},
				Config: FleetTelemetryReceiverConfig{Host: "t.example.com", Port: 443, CA: "ca", Fields: map[string]FleetTelemetryFieldConfig{"Soc": {IntervalSeconds: 10}}},
			})
			if err == nil {
				t.Fatal("expected error")
			}
			tc.checkError(t, err)
		})
	}
}

func TestLegacyHostnameRetry(t *testing.T) {
	t.Parallel()

	var callCount int
	var secondPayload map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		callCount++
		if callCount == 1 {
			w.WriteHeader(http.StatusUnprocessableEntity)
			_, _ = w.Write([]byte(`{"error":"invalid host field"}`))
			return
		}
		if err := json.NewDecoder(r.Body).Decode(&secondPayload); err != nil {
			t.Fatalf("decode: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"response": map[string]any{"configured_vehicles": []string{"VIN001"}},
		})
	}))
	defer server.Close()

	api := NewFleetAPI("https://auth.tesla.com", server.URL, "token", FleetRegionConfig{},
		WithFleetHTTPClient(server.Client()))
	result, err := api.ConfigureTelemetry(context.Background(), FleetTelemetryConfigRequest{
		VINs:   []string{"VIN001"},
		Config: FleetTelemetryReceiverConfig{Host: "t.example.com", Port: 443, CA: "ca", Fields: map[string]FleetTelemetryFieldConfig{"Soc": {IntervalSeconds: 10}}},
	})
	if err != nil {
		t.Fatalf("expected retry to succeed, got: %v", err)
	}
	if callCount != 2 {
		t.Fatalf("expected 2 calls, got %d", callCount)
	}
	if len(result.ConfiguredVehicles) != 1 {
		t.Fatalf("unexpected result: %+v", result)
	}
	config, _ := secondPayload["config"].(map[string]any)
	if _, hasHostname := config["hostname"]; !hasHostname {
		t.Fatalf("second request should use 'hostname', got config: %v", config)
	}
}

func TestJWSRetryOnValidationError(t *testing.T) {
	t.Parallel()

	var callCount int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got, want := r.URL.Path, "/api/1/vehicles/fleet_telemetry_config_jws"; got != want {
			t.Fatalf("path = %q, want %q", got, want)
		}
		callCount++
		if callCount == 1 {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{"error":"invalid hostname field"}`))
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"response": map[string]any{"configured_vehicles": []string{"VIN001"}},
		})
	}))
	defer server.Close()

	ecKey, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	ecdhKey, _ := ecKey.ECDH()
	privKey := protocol.UnmarshalECDHPrivateKey(ecdhKey.Bytes())

	api := NewFleetAPI("https://auth.tesla.com", server.URL, "token", FleetRegionConfig{},
		WithFleetHTTPClient(server.Client()),
		WithFleetPrivateKey(privKey),
	)
	result, err := api.ConfigureTelemetry(context.Background(), FleetTelemetryConfigRequest{
		VINs:   []string{"VIN001"},
		Config: FleetTelemetryReceiverConfig{Host: "t.example.com", Port: 443, CA: "ca", Fields: map[string]FleetTelemetryFieldConfig{"Soc": {IntervalSeconds: 10}}},
	})
	if err != nil {
		t.Fatalf("expected JWS retry to succeed, got: %v", err)
	}
	if callCount != 2 {
		t.Fatalf("expected 2 calls, got %d", callCount)
	}
	if len(result.ConfiguredVehicles) != 1 {
		t.Fatalf("unexpected result: %+v", result)
	}
}

func TestTelemetryConfigOnlyClaimsHostField(t *testing.T) {
	t.Parallel()

	cfg := FleetTelemetryReceiverConfig{
		Host:   "telemetry.example.com",
		Port:   443,
		CA:     "ca-cert",
		Fields: map[string]FleetTelemetryFieldConfig{"Soc": {IntervalSeconds: 5}},
	}

	tests := []struct {
		hostField string
		expectKey string
	}{
		{"host", "host"},
		{"hostname", "hostname"},
	}

	for _, tc := range tests {
		t.Run(tc.hostField, func(t *testing.T) {
			t.Parallel()
			claims, err := telemetryConfigOnlyClaims(cfg, tc.hostField)
			if err != nil {
				t.Fatalf("telemetryConfigOnlyClaims(%q): %v", tc.hostField, err)
			}
			if _, exists := claims[tc.expectKey]; !exists {
				t.Fatalf("expected key %q at top level, got: %v", tc.expectKey, claims)
			}
			if _, hasFields := claims["fields"]; !hasFields {
				t.Fatal("expected 'fields' at top level")
			}
		})
	}
}

func TestNewAPIFleetRequiresConfig(t *testing.T) {
	t.Parallel()

	_, err := NewAPI(APITypeFleet, "global", "", FleetConfig{})
	if err == nil {
		t.Fatal("expected error for missing fleet config")
	}
}

func TestNewAPIReturnsFleetAPI(t *testing.T) {
	t.Parallel()

	api, err := NewAPI(APITypeFleet, "global", "token", FleetConfig{
		Global: FleetRegionConfig{
			ClientID:     "fleet-client",
			ClientSecret: "fleet-secret",
			Audience:     "fleet-audience",
			APIHost:      "https://fleet-api.example.com",
			AuthHost:     "https://auth.tesla.com/oauth2/v3",
		},
	})
	if err != nil {
		t.Fatalf("NewAPI returned error: %v", err)
	}
	if _, ok := api.(*FleetAPI); !ok {
		t.Fatalf("api type = %T, want *FleetAPI", api)
	}
}
