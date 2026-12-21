package config

import (
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/skytt/cyberecho/server/internal/tesla"
)

type Config struct {
	Database      DatabaseConfig    `yaml:"database"`
	HTTP          HTTPConfig        `yaml:"http"`
	Telemetry     TelemetryConfig   `yaml:"telemetry"`
	Wechat        WechatConfig      `yaml:"wechat"`
	Geocoding     GeocodingConfig   `yaml:"geocoding"`
	TeslaOAuth    TeslaOAuthConfig  `yaml:"tesla_oauth"`
	TeslaFleet    tesla.FleetConfig `yaml:"tesla_fleet"`
	EncryptionKey string            `yaml:"encryption_key"`
	JWTSecret     string            `yaml:"jwt_secret"`
	LogLevel      string            `yaml:"log_level"`
}

type GeocodingConfig struct {
	AmapKey    string `yaml:"amap_key"`
	TencentKey string `yaml:"tencent_key"`
}

func (c *Config) SlogLevel() slog.Level {
	switch strings.ToLower(c.LogLevel) {
	case "debug":
		return slog.LevelDebug
	case "warn", "warning":
		return slog.LevelWarn
	case "error":
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}

type DatabaseConfig struct {
	URL string `yaml:"url"`
}

func (d DatabaseConfig) DSN() string {
	return d.URL
}

type HTTPConfig struct {
	Port int `yaml:"port"`
}

type TelemetryConfig struct {
	Port              int    `yaml:"port"`
	ServerCertFile    string `yaml:"server_cert_file"`
	ServerKeyFile     string `yaml:"server_key_file"`
	ClientCAFile      string `yaml:"client_ca_file"`
	RequireClientCert bool   `yaml:"require_client_cert"`
	// CAFile is the PEM cert chain sent to Tesla in fleet_telemetry_config.
	// Falls back to ServerCertFile when empty (direct TLS mode).
	CAFile string `yaml:"ca_file"`
}

// FleetTelemetryCAFile returns the cert chain path for fleet_telemetry_config API.
func (t TelemetryConfig) FleetTelemetryCAFile() string {
	if t.CAFile != "" {
		return t.CAFile
	}
	return t.ServerCertFile
}

type WechatConfig struct {
	AppID     string `yaml:"app_id"`
	AppSecret string `yaml:"app_secret"`
}

type TeslaOAuthConfig struct {
	BaseURL string `yaml:"base_url"`
}

func Load(path string) (*Config, error) {
	var cfg Config

	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read config %s: %w", path, err)
	}
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("parse config: %w", err)
	}

	overrideFromEnv(&cfg)
	return &cfg, nil
}

// overrideFromEnv lets env vars win over file values for secrets.
func overrideFromEnv(cfg *Config) {
	if v := os.Getenv("DATABASE_URL"); v != "" {
		cfg.Database.URL = v
	}
	if v := os.Getenv("ENCRYPTION_KEY"); v != "" {
		cfg.EncryptionKey = v
	}
	if v := os.Getenv("JWT_SECRET"); v != "" {
		cfg.JWTSecret = v
	}
	if v := os.Getenv("WECHAT_APP_ID"); v != "" {
		cfg.Wechat.AppID = v
	}
	if v := os.Getenv("WECHAT_APP_SECRET"); v != "" {
		cfg.Wechat.AppSecret = v
	}
	if v := os.Getenv("AMAP_KEY"); v != "" {
		cfg.Geocoding.AmapKey = v
	}
	if v := os.Getenv("TENCENT_MAP_KEY"); v != "" {
		cfg.Geocoding.TencentKey = v
	}
	if v := os.Getenv("TESLA_OAUTH_BASE_URL"); v != "" {
		cfg.TeslaOAuth.BaseURL = v
	}
	if v := os.Getenv("TELEMETRY_PORT"); v != "" {
		if port, err := strconv.Atoi(v); err == nil {
			cfg.Telemetry.Port = port
		}
	}
	if v := os.Getenv("TELEMETRY_SERVER_CERT_FILE"); v != "" {
		cfg.Telemetry.ServerCertFile = v
	}
	if v := os.Getenv("TELEMETRY_SERVER_KEY_FILE"); v != "" {
		cfg.Telemetry.ServerKeyFile = v
	}
	if v := os.Getenv("TELEMETRY_CLIENT_CA_FILE"); v != "" {
		cfg.Telemetry.ClientCAFile = v
	}
	if v := os.Getenv("TELEMETRY_REQUIRE_CLIENT_CERT"); v != "" {
		cfg.Telemetry.RequireClientCert = strings.EqualFold(v, "true") || v == "1"
	}
	if v := os.Getenv("TELEMETRY_CA_FILE"); v != "" {
		cfg.Telemetry.CAFile = v
	}
	if v := os.Getenv("TESLA_FLEET_PUBLIC_KEY_FILE"); v != "" {
		cfg.TeslaFleet.PublicKeyFile = v
	}
	if v := os.Getenv("TESLA_FLEET_PRIVATE_KEY_FILE"); v != "" {
		cfg.TeslaFleet.PrivateKeyFile = v
	}

	applyFleetRegionEnv(&cfg.TeslaFleet.Global, "TESLA_FLEET_GLOBAL")
	applyFleetRegionEnv(&cfg.TeslaFleet.CN, "TESLA_FLEET_CN")
}

func applyFleetRegionEnv(cfg *tesla.FleetRegionConfig, prefix string) {
	if v := os.Getenv(prefix + "_AUTH_HOST"); v != "" {
		cfg.AuthHost = v
	}
	if v := os.Getenv(prefix + "_API_HOST"); v != "" {
		cfg.APIHost = v
	}
	if v := os.Getenv(prefix + "_CLIENT_ID"); v != "" {
		cfg.ClientID = v
	}
	if v := os.Getenv(prefix + "_CLIENT_SECRET"); v != "" {
		cfg.ClientSecret = v
	}
	if v := os.Getenv(prefix + "_AUDIENCE"); v != "" {
		cfg.Audience = v
	}
	if v := os.Getenv(prefix + "_BASE_URL"); v != "" {
		cfg.BaseURL = v
	}
	if v := os.Getenv(prefix + "_REGISTER_URL"); v != "" {
		cfg.RegisterURL = v
	}
	if v := os.Getenv(prefix + "_PARTNER_TOKEN"); v != "" {
		cfg.PartnerToken = v
	}
	if v := os.Getenv(prefix + "_TELEMETRY_BASE_URL"); v != "" {
		cfg.TelemetryBaseURL = v
	}
}
