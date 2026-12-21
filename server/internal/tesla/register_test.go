package tesla

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestPartnerAccountClientRegister(t *testing.T) {
	t.Parallel()

	var gotAuth string
	var gotBody string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		body, _ := io.ReadAll(r.Body)
		gotBody = string(body)
		w.WriteHeader(http.StatusCreated)
	}))
	defer server.Close()

	client, err := NewPartnerAccountClient("global", FleetConfig{
		Global: FleetRegionConfig{
			BaseURL:      "https://api-global.example.com",
			RegisterURL:  server.URL,
			PartnerToken: "partner-token",
		},
	})
	if err != nil {
		t.Fatalf("NewPartnerAccountClient() error = %v", err)
	}
	if err := client.Register(context.Background(), "api-global.example.com"); err != nil {
		t.Fatalf("Register() error = %v", err)
	}
	if gotAuth != "Bearer partner-token" {
		t.Fatalf("Authorization = %q, want Bearer token", gotAuth)
	}
	if gotBody != `{"domain":"api-global.example.com"}` {
		t.Fatalf("body = %q", gotBody)
	}
}
