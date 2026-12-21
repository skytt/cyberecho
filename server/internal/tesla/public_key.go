package tesla

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/x509"
	"encoding/pem"
	"fmt"
	"net/url"
	"os"
	"strings"
)

const WellKnownPublicKeyPath = "/.well-known/appspecific/com.tesla.3p.public-key.pem"

func LoadPublicKeyPEM(path string) ([]byte, error) {
	path = strings.TrimSpace(path)
	if path == "" {
		return nil, fmt.Errorf("fleet public_key_file 未配置")
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read public key %s: %w", path, err)
	}
	if err := ValidatePublicKeyPEM(data); err != nil {
		return nil, err
	}
	if !strings.HasSuffix(string(data), "\n") {
		data = append(data, '\n')
	}
	return data, nil
}

func ValidatePublicKeyPEM(data []byte) error {
	block, _ := pem.Decode(data)
	if block == nil {
		return fmt.Errorf("invalid public key pem")
	}
	pubAny, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		return fmt.Errorf("parse public key pem: %w", err)
	}
	pub, ok := pubAny.(*ecdsa.PublicKey)
	if !ok {
		return fmt.Errorf("public key must be ECDSA P-256")
	}
	if pub.Curve != elliptic.P256() {
		return fmt.Errorf("public key curve must be prime256v1 (P-256)")
	}
	return nil
}

func DeveloperDomain(baseURL string) (string, error) {
	baseURL = strings.TrimSpace(baseURL)
	if baseURL == "" {
		return "", fmt.Errorf("fleet base_url 未配置")
	}
	parsed, err := url.Parse(baseURL)
	if err != nil {
		return "", fmt.Errorf("parse base_url: %w", err)
	}
	domain := strings.TrimSpace(parsed.Hostname())
	if domain == "" {
		return "", fmt.Errorf("fleet base_url 缺少合法域名")
	}
	return domain, nil
}

func PublicKeyURL(baseURL string) string {
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if baseURL == "" {
		return ""
	}
	return baseURL + WellKnownPublicKeyPath
}

func PairingURL(baseURL, vin string) (string, error) {
	domain, err := DeveloperDomain(baseURL)
	if err != nil {
		return "", err
	}
	u := &url.URL{
		Scheme: "https",
		Host:   "tesla.com",
		Path:   "/_ak/" + domain,
	}
	if vin = strings.TrimSpace(vin); vin != "" {
		q := u.Query()
		q.Set("vin", vin)
		u.RawQuery = q.Encode()
	}
	return u.String(), nil
}

func TelemetryEndpointURL(baseURL string) string {
	baseURL = strings.TrimSpace(baseURL)
	if baseURL == "" {
		return ""
	}
	parsed, err := url.Parse(baseURL)
	if err != nil {
		return strings.TrimRight(baseURL, "/") + "/telemetry/tesla"
	}
	switch parsed.Scheme {
	case "https":
		parsed.Scheme = "wss"
	case "http":
		parsed.Scheme = "ws"
	}
	parsed.Path = strings.TrimRight(parsed.Path, "/") + "/telemetry/tesla"
	parsed.RawQuery = ""
	parsed.Fragment = ""
	return parsed.String()
}
