package service

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"

	"github.com/skytt/cyberecho/server/internal/config"
	"github.com/skytt/cyberecho/server/internal/consts"
	"github.com/skytt/cyberecho/server/internal/crypto"
	"github.com/skytt/cyberecho/server/internal/tesla"
)

type ConfigureFleetTelemetryResult struct {
	UseFleetTelemetry bool
	TelemetryEndpoint string
}

func (s *AuthService) ConfigureFleetTelemetry(ctx context.Context, userID, carID int64) (*ConfigureFleetTelemetryResult, error) {
	car, err := s.repo.GetCar(ctx, carID)
	if err != nil {
		return nil, fmt.Errorf("load car: %w", err)
	}
	if tesla.DefaultAPIType(car.APIType) != tesla.APITypeFleet {
		return nil, fmt.Errorf("当前活跃车辆不是 Fleet 车辆")
	}

	cred, err := s.repo.GetTeslaCredential(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("load tesla credential: %w", err)
	}
	cfg, err := s.resolveFleetRegion(cred.Region)
	if err != nil {
		return nil, err
	}

	configureReq, err := buildFleetTelemetryConfigRequest(cfg, s.telemetry, car.VIN)
	if err != nil {
		return nil, err
	}

	accessToken, err := crypto.Decrypt(s.encKey, cred.AccessTokenEnc)
	if err != nil {
		return nil, fmt.Errorf("decrypt access token: %w", err)
	}
	refreshToken, err := crypto.Decrypt(s.encKey, cred.RefreshTokenEnc)
	if err != nil {
		return nil, fmt.Errorf("decrypt refresh token: %w", err)
	}

	baseAPI, err := s.newTeslaAPI(tesla.APITypeFleet, cred.Region, string(accessToken))
	if err != nil {
		return nil, err
	}
	configurer, ok := baseAPI.(tesla.TelemetryConfigurer)
	if !ok {
		return nil, fmt.Errorf("当前 API 类型不支持 fleet telemetry 配置")
	}

	result, err := configurer.ConfigureTelemetry(ctx, configureReq)
	if errors.Is(err, tesla.ErrUnauthorized) {
		tok, refreshErr := baseAPI.RefreshToken(ctx, string(refreshToken))
		if refreshErr != nil {
			return nil, fmt.Errorf("refresh fleet token: %w", refreshErr)
		}
		if err := s.saveTeslaCredentialTokens(ctx, cred.ID, tok); err != nil {
			return nil, err
		}
		baseAPI.SetToken(tok.AccessToken)
		result, err = configurer.ConfigureTelemetry(ctx, configureReq)
	}
	if err != nil {
		return nil, fmt.Errorf("configure fleet telemetry: %w", err)
	}
	if reason := fleetTelemetrySkippedReason(result, car.VIN); reason != "" {
		return nil, fmt.Errorf("Tesla 未接受当前车辆的 telemetry 配置: %s", reason)
	}

	settings, err := s.repo.GetCarSettings(ctx, carID)
	if err != nil {
		return nil, fmt.Errorf("load car settings: %w", err)
	}
	settings.UseFleetTelemetry = true
	if err := s.repo.UpdateCarSettings(ctx, carID, settings); err != nil {
		return nil, fmt.Errorf("save car settings: %w", err)
	}

	// Restart the collector so it picks up the new UseFleetTelemetry flag.
	if err := s.repo.NotifyCollector(ctx, "restart", carID); err != nil {
		return nil, fmt.Errorf("notify collector restart: %w", err)
	}

	return &ConfigureFleetTelemetryResult{
		UseFleetTelemetry: true,
		TelemetryEndpoint: tesla.TelemetryEndpointURL(cfg.TelemetryBaseURL),
	}, nil
}

func buildFleetTelemetryConfigRequest(cfg tesla.FleetRegionConfig, telemetryCfg config.TelemetryConfig, vin string) (tesla.FleetTelemetryConfigRequest, error) {
	vin = strings.TrimSpace(vin)
	if vin == "" {
		return tesla.FleetTelemetryConfigRequest{}, fmt.Errorf("fleet vehicle vin is empty")
	}
	if strings.TrimSpace(cfg.TelemetryBaseURL) == "" {
		return tesla.FleetTelemetryConfigRequest{}, fmt.Errorf("fleet telemetry_base_url 未配置")
	}
	if missing := fleetReceiverMissingConfig(telemetryCfg); len(missing) > 0 {
		return tesla.FleetTelemetryConfigRequest{}, fmt.Errorf("telemetry receiver 配置缺失: %s", strings.Join(missing, ", "))
	}

	host, port, err := parseFleetTelemetryReceiver(cfg.TelemetryBaseURL)
	if err != nil {
		return tesla.FleetTelemetryConfigRequest{}, err
	}
	ca, err := loadFleetTelemetryCA(telemetryCfg.FleetTelemetryCAFile())
	if err != nil {
		return tesla.FleetTelemetryConfigRequest{}, err
	}

	return tesla.FleetTelemetryConfigRequest{
		VINs: []string{vin},
		Config: tesla.FleetTelemetryReceiverConfig{
			Host:   host,
			Port:   port,
			CA:     ca,
			Fields: defaultFleetTelemetryFields(),
		},
	}, nil
}

func parseFleetTelemetryReceiver(baseURL string) (string, int, error) {
	parsed, err := url.Parse(strings.TrimSpace(baseURL))
	if err != nil {
		return "", 0, fmt.Errorf("parse telemetry_base_url: %w", err)
	}
	host := strings.TrimSpace(parsed.Hostname())
	if host == "" {
		return "", 0, fmt.Errorf("fleet telemetry_base_url 缺少合法域名")
	}
	if portText := strings.TrimSpace(parsed.Port()); portText != "" {
		port, err := strconv.Atoi(portText)
		if err != nil || port <= 0 {
			return "", 0, fmt.Errorf("fleet telemetry_base_url 端口无效")
		}
		return host, port, nil
	}
	switch strings.ToLower(strings.TrimSpace(parsed.Scheme)) {
	case "https", "wss", "":
		return host, 443, nil
	case "http", "ws":
		return host, 80, nil
	default:
		return "", 0, fmt.Errorf("fleet telemetry_base_url scheme 不支持: %s", parsed.Scheme)
	}
}

func loadFleetTelemetryCA(certFile string) (string, error) {
	data, err := os.ReadFile(strings.TrimSpace(certFile))
	if err != nil {
		return "", fmt.Errorf("read telemetry server cert %s: %w", certFile, err)
	}
	pem := strings.TrimSpace(string(data))
	if pem == "" {
		return "", fmt.Errorf("telemetry server cert is empty")
	}
	return pem + "\n", nil
}

func defaultFleetTelemetryFields() map[string]tesla.FleetTelemetryFieldConfig {
	const (
		realtime = consts.TelemetryIntervalRealtime
		active   = consts.TelemetryIntervalActive
		passive  = consts.TelemetryIntervalPassive
	)

	fc := func(interval int) tesla.FleetTelemetryFieldConfig {
		return tesla.FleetTelemetryFieldConfig{IntervalSeconds: interval}
	}
	fcDelta := func(interval int, delta float64) tesla.FleetTelemetryFieldConfig {
		return tesla.FleetTelemetryFieldConfig{IntervalSeconds: interval, MinimumDelta: &delta}
	}

	return map[string]tesla.FleetTelemetryFieldConfig{
		// Realtime — driving
		"Location":      fc(realtime),
		"GpsHeading":    fc(realtime),
		"VehicleSpeed":  fc(realtime),
		"Gear":          fc(realtime),
		"PackVoltage":   fc(realtime),
		"PackCurrent":   fc(realtime),
		// Active — charging & climate
		"DetailedChargeState":  fc(active),
		"ChargeState":          fc(active),
		"ACChargingPower":      fc(active),
		"DCChargingPower":      fc(active),
		"ChargerVoltage":       fc(active),
		"ChargeCurrentRequest": fc(active),
		"ChargePortDoorOpen":   fc(active),
		"BatteryLevel":         fc(active),
		"ACChargingEnergyIn":   fc(active),
		"DCChargingEnergyIn":   fc(active),
		"InsideTemp":           fc(active),
		"OutsideTemp":          fc(active),
		"HvacPower":            fc(active),
		"HvacFanStatus":        fc(active),
		"DefrostMode":          fc(active),
		"BatteryHeaterOn":      fc(active),
		"NotEnoughPowerToHeat": fc(active),
		"FastChargerPresent":   fc(active),
		"ModuleTempMax":        fc(active),
		"ModuleTempMin":        fc(active),

		// Passive — slow-changing
		"RatedRange":                  fc(passive),
		"EstBatteryRange":             fc(passive),
		"IdealBatteryRange":           fc(passive),
		"ChargeLimitSoc":              fc(passive),
		"ChargeCurrentRequestMax":     fc(passive),
		"ChargerPhases":               fc(passive),
		"ChargeRateMilePerHour":       fc(passive),
		"ChargingCableType":           fc(passive),
		"TimeToFullCharge":            fc(passive),
		"FastChargerType":             fc(passive),
		"RearDefrostEnabled":          fc(passive),
		"HvacLeftTemperatureRequest":  fc(passive),
		"HvacRightTemperatureRequest": fc(passive),
		"ClimateKeeperMode":           fc(passive),
		"Odometer":                    fc(passive),
		"Locked":                      fc(passive),
		"SentryMode":                  fc(passive),

		// TPMS — override firmware default minimum_delta (0.1 atm)
		// to capture gradual pressure changes during drives.
		"TpmsPressureFl": fcDelta(passive, 0.001),
		"TpmsPressureFr": fcDelta(passive, 0.001),
		"TpmsPressureRl": fcDelta(passive, 0.001),
		"TpmsPressureRr": fcDelta(passive, 0.001),
	}
}

func fleetTelemetrySkippedReason(result *tesla.FleetTelemetryConfigResult, vin string) string {
	vin = strings.TrimSpace(vin)
	if result == nil {
		return "Tesla 未返回 configure 结果"
	}
	for reason, vins := range result.SkippedVehicles {
		for _, skippedVIN := range vins {
			if strings.EqualFold(strings.TrimSpace(skippedVIN), vin) {
				return reason
			}
		}
	}
	if len(result.ConfiguredVehicles) > 0 {
		for _, configuredVIN := range result.ConfiguredVehicles {
			if strings.EqualFold(strings.TrimSpace(configuredVIN), vin) {
				return ""
			}
		}
		return "configured_vehicles 未包含目标车辆"
	}
	return ""
}

func (s *AuthService) saveTeslaCredentialTokens(ctx context.Context, credID int64, tok *tesla.AuthToken) error {
	accessEnc, err := crypto.Encrypt(s.encKey, []byte(tok.AccessToken))
	if err != nil {
		return fmt.Errorf("encrypt access token: %w", err)
	}
	refreshEnc, err := crypto.Encrypt(s.encKey, []byte(tok.RefreshToken))
	if err != nil {
		return fmt.Errorf("encrypt refresh token: %w", err)
	}
	if err := s.repo.UpdateTeslaCredentialTokens(ctx, credID, accessEnc, refreshEnc, tok.ExpiresAt); err != nil {
		return fmt.Errorf("update tesla credential tokens: %w", err)
	}
	return nil
}

func (s *AuthService) FleetPublicKeyPEM() ([]byte, error) {
	return tesla.LoadPublicKeyPEM(s.fleet.PublicKeyFile)
}

// FleetPairingURL returns the Tesla virtual key pairing URL for a given VIN.
func (s *AuthService) FleetPairingURL(vin string) (string, error) {
	baseURL := s.fleet.CN.BaseURL
	if baseURL == "" {
		baseURL = s.fleet.Global.BaseURL
	}
	if baseURL == "" {
		baseURL = s.baseURL
	}
	return tesla.PairingURL(baseURL, vin)
}

func (s *AuthService) resolveFleetRegion(region string) (tesla.FleetRegionConfig, error) {
	endpoints, err := tesla.EndpointsForRegion(region)
	if err != nil {
		return tesla.FleetRegionConfig{}, err
	}
	return s.fleet.Resolve(region, endpoints)
}

func fleetReceiverMissingConfig(cfg config.TelemetryConfig) []string {
	var missing []string
	if strings.TrimSpace(cfg.FleetTelemetryCAFile()) == "" {
		missing = append(missing, "telemetry.ca_file (or telemetry.server_cert_file)")
	}
	return missing
}
