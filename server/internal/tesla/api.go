package tesla

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/teslamotors/vehicle-command/pkg/protocol"
)

const (
	APITypeOwner = "owner"
	APITypeFleet = "fleet"
)

// Endpoints holds per-region Tesla API base URLs.
type Endpoints struct {
	AuthHost         string
	APIHost          string
	WSSHost          string
	FleetAuthHost    string
	FleetAPIHost     string
	FleetRegisterURL string
}

func EndpointsForRegion(region string) (Endpoints, error) {
	switch normalizeRegion(region) {
	case "cn":
		return Endpoints{
			AuthHost:         "https://auth.tesla.cn/oauth2/v3",
			APIHost:          "https://owner-api.vn.cloud.tesla.cn",
			WSSHost:          "wss://streaming.vn.cloud.tesla.cn",
			FleetAuthHost:    "https://auth.tesla.cn/oauth2/v3",
			FleetAPIHost:     "https://fleet-api.prd.cn.vn.cloud.tesla.cn",
			FleetRegisterURL: "https://fleet-api.prd.cn.vn.cloud.tesla.cn/api/1/partner_accounts",
		}, nil
	case "global":
		return Endpoints{
			AuthHost:         "https://auth.tesla.com/oauth2/v3",
			APIHost:          "https://owner-api.teslamotors.com",
			WSSHost:          "wss://streaming.vn.teslamotors.com",
			FleetAuthHost:    "https://auth.tesla.com/oauth2/v3",
			FleetAPIHost:     "https://fleet-api.prd.na.vn.cloud.tesla.com",
			FleetRegisterURL: "https://fleet-api.prd.cn.vn.cloud.tesla.cn/api/1/partner_accounts",
		}, nil
	default:
		return Endpoints{}, fmt.Errorf("unknown tesla region: %q", region)
	}
}

type FleetRegionConfig struct {
	AuthHost         string `yaml:"auth_host"`
	APIHost          string `yaml:"api_host"`
	ClientID         string `yaml:"client_id"`
	ClientSecret     string `yaml:"client_secret"`
	Audience         string `yaml:"audience"`
	BaseURL          string `yaml:"base_url"`
	RegisterURL      string `yaml:"register_url"`
	PartnerToken     string `yaml:"partner_token"`
	TelemetryBaseURL string `yaml:"telemetry_base_url"`
}

type FleetConfig struct {
	PublicKeyFile  string            `yaml:"public_key_file"`
	PrivateKeyFile string            `yaml:"private_key_file"`
	Global         FleetRegionConfig `yaml:"global"`
	CN             FleetRegionConfig `yaml:"cn"`
}

func (c FleetConfig) ForRegion(region string) (FleetRegionConfig, error) {
	switch normalizeRegion(region) {
	case "cn":
		return c.CN, nil
	case "global":
		return c.Global, nil
	default:
		return FleetRegionConfig{}, fmt.Errorf("unknown tesla region: %q", region)
	}
}

func (c FleetConfig) Resolve(region string, endpoints Endpoints) (FleetRegionConfig, error) {
	cfg, err := c.ForRegion(region)
	if err != nil {
		return FleetRegionConfig{}, err
	}
	if strings.TrimSpace(cfg.AuthHost) == "" {
		cfg.AuthHost = endpoints.FleetAuthHost
	}
	if strings.TrimSpace(cfg.APIHost) == "" {
		cfg.APIHost = endpoints.FleetAPIHost
	}
	if strings.TrimSpace(cfg.RegisterURL) == "" {
		cfg.RegisterURL = endpoints.FleetRegisterURL
	}
	cfg.BaseURL = strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/")
	cfg.RegisterURL = strings.TrimSpace(cfg.RegisterURL)
	cfg.PartnerToken = strings.TrimSpace(cfg.PartnerToken)
	cfg.TelemetryBaseURL = strings.TrimRight(strings.TrimSpace(cfg.TelemetryBaseURL), "/")
	return cfg, nil
}

func (c FleetRegionConfig) validateForAPI() error {
	if strings.TrimSpace(c.AuthHost) == "" {
		return fmt.Errorf("fleet auth_host 未配置")
	}
	if strings.TrimSpace(c.APIHost) == "" {
		return fmt.Errorf("fleet api_host 未配置")
	}
	if strings.TrimSpace(c.ClientID) == "" {
		return fmt.Errorf("fleet client_id 未配置")
	}
	if strings.TrimSpace(c.ClientSecret) == "" {
		return fmt.Errorf("fleet client_secret 未配置")
	}
	return nil
}

func (c FleetRegionConfig) validateForOAuth() error {
	if err := c.validateForAPI(); err != nil {
		return err
	}
	if strings.TrimSpace(c.Audience) == "" {
		return fmt.Errorf("fleet audience 未配置")
	}
	return nil
}

func (c FleetRegionConfig) validateForPartnerRegistration() error {
	if strings.TrimSpace(c.BaseURL) == "" {
		return fmt.Errorf("fleet base_url 未配置")
	}
	if strings.TrimSpace(c.RegisterURL) == "" {
		return fmt.Errorf("fleet register_url 未配置")
	}
	if strings.TrimSpace(c.PartnerToken) == "" {
		return fmt.Errorf("fleet partner_token 未配置")
	}
	return nil
}

func NormalizeAPIType(apiType string) string {
	return strings.ToLower(strings.TrimSpace(apiType))
}

func DefaultAPIType(apiType string) string {
	if normalized := NormalizeAPIType(apiType); normalized != "" {
		return normalized
	}
	return APITypeOwner
}

func IsKnownAPIType(apiType string) bool {
	switch NormalizeAPIType(apiType) {
	case "", APITypeOwner, APITypeFleet:
		return true
	default:
		return false
	}
}

func normalizeRegion(region string) string {
	return strings.ToLower(strings.TrimSpace(region))
}

// VehicleID carries both identifiers — each API impl uses what it needs.
// Owner API uses the numeric ID; Fleet API uses VIN.
type VehicleID struct {
	ID       int64  // Owner API: numeric id (json "id"), used for REST paths
	DeviceID int64  // Owner API: vehicle_id (json "vehicle_id"), used for streaming tag
	VIN      string // Fleet API: 17-char VIN
}

// API abstracts Tesla vehicle data access.
type API interface {
	SetToken(token string)
	RefreshToken(ctx context.Context, refreshToken string) (*AuthToken, error)
	ListVehicles(ctx context.Context) ([]Vehicle, error)
	GetVehicle(ctx context.Context, vid VehicleID) (*Vehicle, error)
	GetVehicleData(ctx context.Context, vid VehicleID) (*VehicleData, error)
	WakeUp(ctx context.Context, vid VehicleID) error
	StreamVehicle(ctx context.Context, vid VehicleID, ch chan<- StreamData) error
}

type OAuthAPI interface {
	API
	AuthorizationURL(redirectURI, state, codeVerifier string) string
	ExchangeCode(ctx context.Context, code, redirectURI, codeVerifier string) (*AuthToken, error)
}

// TelemetryConfigurer is implemented by API backends that support fleet telemetry configuration.
type TelemetryConfigurer interface {
	ConfigureTelemetry(ctx context.Context, req FleetTelemetryConfigRequest) (*FleetTelemetryConfigResult, error)
}

func NewAPI(apiType, region, accessToken string, fleet FleetConfig) (API, error) {
	endpoints, err := EndpointsForRegion(region)
	if err != nil {
		return nil, err
	}

	switch DefaultAPIType(apiType) {
	case APITypeOwner:
		return NewOwnerAPI(endpoints.AuthHost, endpoints.APIHost, endpoints.WSSHost, accessToken), nil
	case APITypeFleet:
		cfg, err := fleet.Resolve(region, endpoints)
		if err != nil {
			return nil, err
		}
		if err := cfg.validateForAPI(); err != nil {
			return nil, err
		}
		return NewFleetAPI(cfg.AuthHost, cfg.APIHost, accessToken, cfg, loadFleetPrivateKeyOpt(fleet.PrivateKeyFile)...), nil
	default:
		return nil, fmt.Errorf("unknown tesla api_type: %q", apiType)
	}
}

func NewOAuthAPI(apiType, region, accessToken string, fleet FleetConfig) (OAuthAPI, error) {
	endpoints, err := EndpointsForRegion(region)
	if err != nil {
		return nil, err
	}

	switch DefaultAPIType(apiType) {
	case APITypeOwner:
		return NewOwnerAPI(endpoints.AuthHost, endpoints.APIHost, endpoints.WSSHost, accessToken), nil
	case APITypeFleet:
		cfg, err := fleet.Resolve(region, endpoints)
		if err != nil {
			return nil, err
		}
		if err := cfg.validateForOAuth(); err != nil {
			return nil, err
		}
		return NewFleetAPI(cfg.AuthHost, cfg.APIHost, accessToken, cfg, loadFleetPrivateKeyOpt(fleet.PrivateKeyFile)...), nil
	default:
		return nil, fmt.Errorf("unknown tesla api_type: %q", apiType)
	}
}

// loadFleetPrivateKeyOpt loads the ECDH private key for Schnorr signing if configured.
func loadFleetPrivateKeyOpt(path string) []FleetAPIOption {
	if strings.TrimSpace(path) == "" {
		return nil
	}
	key, err := protocol.LoadPrivateKey(path)
	if err != nil {
		slog.Warn("failed to load fleet private key, JWS signing disabled", "path", path, "error", err)
		return nil
	}
	return []FleetAPIOption{WithFleetPrivateKey(key)}
}

type AuthToken struct {
	AccessToken  string    `json:"access_token"`
	RefreshToken string    `json:"refresh_token"`
	ExpiresIn    int       `json:"expires_in"`
	ExpiresAt    time.Time `json:"expires_at"`
}

type Vehicle struct {
	ID          int64  `json:"id"`
	VehicleID   int64  `json:"vehicle_id"`
	VIN         string `json:"vin"`
	DisplayName string `json:"display_name"`
	State       string `json:"state"` // online, asleep, offline
	OptionCodes string `json:"option_codes"`
	InService   bool   `json:"in_service"`
}

type VehicleData struct {
	Vehicle
	ChargeState   *ChargeState   `json:"charge_state"`
	ClimateState  *ClimateState  `json:"climate_state"`
	DriveState    *DriveState    `json:"drive_state"`
	VehicleConfig *VehicleConfig `json:"vehicle_config"`
	VehicleState  *VehicleState  `json:"vehicle_state"`
}

type ChargeState struct {
	BatteryLevel               *int     `json:"battery_level"`
	BatteryRange               *float64 `json:"battery_range"`
	EstBatteryRange            *float64 `json:"est_battery_range"`
	IdealBatteryRange          *float64 `json:"ideal_battery_range"`
	ChargingState              *string  `json:"charging_state"`
	ChargeEnergyAdded          *float64 `json:"charge_energy_added"`
	ChargeEnergyUsedAC         *float64 `json:"-"` // telemetry-only: wall-side energy for AC sessions — also update CarryTelemetryOnlyFields in merge.go
	ChargeLimitSOC             *int     `json:"charge_limit_soc"`
	ChargerPower               *int     `json:"charger_power"`
	ChargerVoltage             *int     `json:"charger_voltage"`
	ChargerActualCurrent       *int     `json:"charger_actual_current"`
	ChargerPilotCurrent        *int     `json:"charger_pilot_current"`
	ChargerPhases              *int     `json:"charger_phases"`
	ChargePortDoorOpen         *bool    `json:"charge_port_door_open"`
	ChargeRate                 *float64 `json:"charge_rate"`
	ConnChargeCable            *string  `json:"conn_charge_cable"`
	FastChargerPresent         *bool    `json:"fast_charger_present"`
	FastChargerBrand           *string  `json:"fast_charger_brand"`
	FastChargerType            *string  `json:"fast_charger_type"`
	TimeToFullCharge           *float64 `json:"time_to_full_charge"`
	ChargeCurrentRequest       *int     `json:"charge_current_request"`
	ChargeCurrentRequestMax    *int     `json:"charge_current_request_max"`
	BatteryHeaterOn            *bool    `json:"battery_heater_on"`
	NotEnoughPowerToHeat       *bool    `json:"not_enough_power_to_heat"`
	Timestamp                  int64    `json:"timestamp"`
}

type ClimateState struct {
	InsideTemp           *float64 `json:"inside_temp"`
	OutsideTemp          *float64 `json:"outside_temp"`
	DriverTempSetting    *float64 `json:"driver_temp_setting"`
	PassengerTempSetting *float64 `json:"passenger_temp_setting"`
	IsClimateOn          *bool    `json:"is_climate_on"`
	IsPreconditioning    *bool    `json:"is_preconditioning"`
	IsFrontDefrosterOn   *bool    `json:"is_front_defroster_on"`
	IsRearDefrosterOn    *bool    `json:"is_rear_defroster_on"`
	FanStatus            *int     `json:"fan_status"`
	ClimateKeeperMode    *string  `json:"climate_keeper_mode"`
	BatteryHeater        *bool    `json:"battery_heater"`
	BatteryHeaterNoPower *bool    `json:"battery_heater_no_power"`
	ModuleTempMax        *float64 `json:"-"` // telemetry-only: battery module max temperature (°C) — also update CarryTelemetryOnlyFields in merge.go
	ModuleTempMin        *float64 `json:"-"` // telemetry-only: battery module min temperature (°C) — also update CarryTelemetryOnlyFields in merge.go
	Timestamp            int64    `json:"timestamp"`
}

type DriveState struct {
	Latitude                    *float64 `json:"latitude"`
	Longitude                   *float64 `json:"longitude"`
	Heading                     *int     `json:"heading"`
	Speed                       *int     `json:"speed"`
	Power                       *int     `json:"power"`
	ShiftState                  *string  `json:"shift_state"`
	GpsAsOf      *int64 `json:"gps_as_of"`
	Timestamp    int64  `json:"timestamp"`
	DebugRawGear *int   `json:"-"` // diagnostic: raw protobuf Gear enum when ShiftState is filtered
}

type VehicleConfig struct {
	CarType       *string `json:"car_type"`
	TrimBadging   *string `json:"trim_badging"`
	ExteriorColor *string `json:"exterior_color"`
	WheelType     *string `json:"wheel_type"`
	SpoilerType   *string `json:"spoiler_type"`
	RoofColor     *string `json:"roof_color"`
}

type VehicleState struct {
	Odometer           *float64        `json:"odometer"`
	Locked             *bool           `json:"locked"`
	SentryMode         *bool           `json:"sentry_mode"`
	IsUserPresent      *bool           `json:"is_user_present"`
	CarVersion         *string         `json:"car_version"`
	CenterDisplayState *int            `json:"center_display_state"`
	DF                 *int            `json:"df"`
	DR                 *int            `json:"dr"`
	PF                 *int            `json:"pf"`
	PR                 *int            `json:"pr"`
	FT                 *int            `json:"ft"`
	RT                 *int            `json:"rt"`
	FDWindow           *int            `json:"fd_window"`
	FPWindow           *int            `json:"fp_window"`
	RDWindow           *int            `json:"rd_window"`
	RPWindow           *int            `json:"rp_window"`
	SoftwareUpdate     *SoftwareUpdate `json:"software_update"`
	TpmsPressureFL     *float64        `json:"tpms_pressure_fl"`
	TpmsPressureFR     *float64        `json:"tpms_pressure_fr"`
	TpmsPressureRL     *float64        `json:"tpms_pressure_rl"`
	TpmsPressureRR     *float64        `json:"tpms_pressure_rr"`
	VehicleName        *string         `json:"vehicle_name"`
	Timestamp          int64           `json:"timestamp"`
}

type SoftwareUpdate struct {
	Status  string `json:"status"`
	Version string `json:"version"`
}

type StreamData struct {
	Time       time.Time `json:"time"`
	Speed      *int      `json:"speed"`
	Odometer   *float64  `json:"odometer"`
	SOC        *int      `json:"soc"`
	Elevation  *int      `json:"elevation"`
	EstHeading *int      `json:"est_heading"`
	EstLat     *float64  `json:"est_lat"`
	EstLng     *float64  `json:"est_lng"`
	Power      *int      `json:"power"`
	ShiftState *string   `json:"shift_state"`
	Range      *int      `json:"range"`
	EstRange   *int      `json:"est_range"`
	Heading    *int      `json:"heading"`
}
