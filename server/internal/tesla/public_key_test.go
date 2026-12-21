package tesla

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"os"
	"path/filepath"
	"testing"
)

func TestLoadPublicKeyPEM(t *testing.T) {
	t.Parallel()

	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("generate key: %v", err)
	}
	der, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		t.Fatalf("marshal public key: %v", err)
	}
	pemBytes := pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: der})

	path := filepath.Join(t.TempDir(), "public-key.pem")
	if err := os.WriteFile(path, pemBytes, 0o600); err != nil {
		t.Fatalf("write public key: %v", err)
	}

	loaded, err := LoadPublicKeyPEM(path)
	if err != nil {
		t.Fatalf("LoadPublicKeyPEM() error = %v", err)
	}
	if string(loaded) != string(pemBytes) {
		t.Fatalf("LoadPublicKeyPEM() mismatch")
	}
}

func TestPairingURL(t *testing.T) {
	t.Parallel()

	got, err := PairingURL("https://api-global.example.com", "5YJ3E1EA7JF000001")
	if err != nil {
		t.Fatalf("PairingURL() error = %v", err)
	}
	want := "https://tesla.com/_ak/api-global.example.com?vin=5YJ3E1EA7JF000001"
	if got != want {
		t.Fatalf("PairingURL() = %q, want %q", got, want)
	}
}

func TestDeveloperDomain(t *testing.T) {
	t.Parallel()

	got, err := DeveloperDomain("https://api-cn.example.com:8443")
	if err != nil {
		t.Fatalf("DeveloperDomain() error = %v", err)
	}
	if got != "api-cn.example.com" {
		t.Fatalf("DeveloperDomain() = %q, want %q", got, "api-cn.example.com")
	}
}

func TestTelemetryEndpointURL(t *testing.T) {
	t.Parallel()

	if got := TelemetryEndpointURL("https://telemetry.example.com"); got != "wss://telemetry.example.com/telemetry/tesla" {
		t.Fatalf("TelemetryEndpointURL() = %q", got)
	}
}
