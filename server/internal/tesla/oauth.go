package tesla

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	ownerAPIClientID = "ownerapi"
	ownerAPIScope    = "openid email offline_access"
)

// AuthorizationURL builds the Tesla OAuth authorize URL for browser redirect.
func (o *OwnerAPI) AuthorizationURL(redirectURI, state, codeVerifier string) string {
	query := url.Values{
		"client_id":             {ownerAPIClientID},
		"code_challenge":        {pkceCodeChallenge(codeVerifier)},
		"code_challenge_method": {"S256"},
		"redirect_uri":          {redirectURI},
		"response_type":         {"code"},
		"scope":                 {ownerAPIScope},
		"state":                 {state},
	}
	return o.authHost + "/authorize?" + query.Encode()
}

// ExchangeCode exchanges an authorization code for Tesla tokens.
func (o *OwnerAPI) ExchangeCode(ctx context.Context, code, redirectURI, codeVerifier string) (*AuthToken, error) {
	data := url.Values{
		"grant_type":    {"authorization_code"},
		"client_id":     {ownerAPIClientID},
		"code":          {code},
		"redirect_uri":  {redirectURI},
		"code_verifier": {codeVerifier},
	}
	return o.exchangeToken(ctx, data)
}

func (o *OwnerAPI) exchangeToken(ctx context.Context, data url.Values) (*AuthToken, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, o.authHost+"/token", strings.NewReader(data.Encode()))
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := o.httpClient.Do(req)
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

func pkceCodeChallenge(verifier string) string {
	sum := sha256.Sum256([]byte(verifier))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}
