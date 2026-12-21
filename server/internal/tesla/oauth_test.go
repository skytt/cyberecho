package tesla

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"
)

func TestOwnerAPIAuthorizationURL(t *testing.T) {
	t.Parallel()

	api := NewOwnerAPI("https://auth.tesla.com/oauth2/v3", "", "", "")
	redirectURI := "https://app.example.com/oauth/tesla/callback"
	state := "state-123"
	verifier := "verifier-xyz"

	rawURL := api.AuthorizationURL(redirectURI, state, verifier)
	parsed, err := url.Parse(rawURL)
	if err != nil {
		t.Fatalf("parse authorize url: %v", err)
	}
	query := parsed.Query()

	if got, want := parsed.Scheme, "https"; got != want {
		t.Fatalf("scheme = %q, want %q", got, want)
	}
	if got, want := parsed.Host, "auth.tesla.com"; got != want {
		t.Fatalf("host = %q, want %q", got, want)
	}
	if got, want := parsed.Path, "/oauth2/v3/authorize"; got != want {
		t.Fatalf("path = %q, want %q", got, want)
	}
	if got, want := query.Get("client_id"), ownerAPIClientID; got != want {
		t.Fatalf("client_id = %q, want %q", got, want)
	}
	if got, want := query.Get("response_type"), "code"; got != want {
		t.Fatalf("response_type = %q, want %q", got, want)
	}
	if got, want := query.Get("scope"), ownerAPIScope; got != want {
		t.Fatalf("scope = %q, want %q", got, want)
	}
	if got, want := query.Get("redirect_uri"), redirectURI; got != want {
		t.Fatalf("redirect_uri = %q, want %q", got, want)
	}
	if got, want := query.Get("state"), state; got != want {
		t.Fatalf("state = %q, want %q", got, want)
	}
	if got, want := query.Get("code_challenge_method"), "S256"; got != want {
		t.Fatalf("code_challenge_method = %q, want %q", got, want)
	}
	if got, want := query.Get("code_challenge"), pkceCodeChallenge(verifier); got != want {
		t.Fatalf("code_challenge = %q, want %q", got, want)
	}
}

func TestOwnerAPIExchangeCode(t *testing.T) {
	t.Parallel()

	var capturedPath string
	var capturedMethod string
	var capturedContentType string
	var capturedForm url.Values

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		capturedPath = r.URL.Path
		capturedMethod = r.Method
		capturedContentType = r.Header.Get("Content-Type")
		if err := r.ParseForm(); err != nil {
			t.Fatalf("parse form: %v", err)
		}
		capturedForm = r.PostForm
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"access_token":  "access-token",
			"refresh_token": "refresh-token",
			"expires_in":    3600,
		})
	}))
	defer server.Close()

	api := NewOwnerAPI(server.URL, "", "", "", WithHTTPClient(server.Client()))
	redirectURI := "https://app.example.com/oauth/tesla/callback"
	verifier := "verifier-xyz"

	tok, err := api.ExchangeCode(context.Background(), "auth-code", redirectURI, verifier)
	if err != nil {
		t.Fatalf("ExchangeCode returned error: %v", err)
	}

	if got, want := capturedMethod, http.MethodPost; got != want {
		t.Fatalf("method = %q, want %q", got, want)
	}
	if got, want := capturedPath, "/token"; got != want {
		t.Fatalf("path = %q, want %q", got, want)
	}
	if got, want := capturedContentType, "application/x-www-form-urlencoded"; got != want {
		t.Fatalf("content-type = %q, want %q", got, want)
	}
	if got, want := capturedForm.Get("grant_type"), "authorization_code"; got != want {
		t.Fatalf("grant_type = %q, want %q", got, want)
	}
	if got, want := capturedForm.Get("client_id"), ownerAPIClientID; got != want {
		t.Fatalf("client_id = %q, want %q", got, want)
	}
	if got, want := capturedForm.Get("code"), "auth-code"; got != want {
		t.Fatalf("code = %q, want %q", got, want)
	}
	if got, want := capturedForm.Get("redirect_uri"), redirectURI; got != want {
		t.Fatalf("redirect_uri = %q, want %q", got, want)
	}
	if got, want := capturedForm.Get("code_verifier"), verifier; got != want {
		t.Fatalf("code_verifier = %q, want %q", got, want)
	}
	if tok.AccessToken != "access-token" || tok.RefreshToken != "refresh-token" {
		t.Fatalf("unexpected token payload: %+v", tok)
	}
	if tok.ExpiresIn != 3600 {
		t.Fatalf("expires_in = %d, want 3600", tok.ExpiresIn)
	}
	if time.Until(tok.ExpiresAt) <= 0 {
		t.Fatalf("expires_at should be in the future: %v", tok.ExpiresAt)
	}
}

func TestOwnerAPIExchangeCodeUnauthorized(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer server.Close()

	api := NewOwnerAPI(server.URL, "", "", "", WithHTTPClient(server.Client()))
	_, err := api.ExchangeCode(context.Background(), "auth-code", "https://app.example.com/callback", "verifier")
	if err != ErrUnauthorized {
		t.Fatalf("error = %v, want %v", err, ErrUnauthorized)
	}
}
