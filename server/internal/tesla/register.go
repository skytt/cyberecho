package tesla

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

type PartnerAccountClient struct {
	registerURL  string
	partnerToken string
	httpClient   *http.Client
}

type PartnerAccountClientOption func(*PartnerAccountClient)

func WithPartnerHTTPClient(c *http.Client) PartnerAccountClientOption {
	return func(p *PartnerAccountClient) { p.httpClient = c }
}

func NewPartnerAccountClient(region string, fleet FleetConfig, opts ...PartnerAccountClientOption) (*PartnerAccountClient, error) {
	endpoints, err := EndpointsForRegion(region)
	if err != nil {
		return nil, err
	}
	cfg, err := fleet.Resolve(region, endpoints)
	if err != nil {
		return nil, err
	}
	if err := cfg.validateForPartnerRegistration(); err != nil {
		return nil, err
	}

	client := &PartnerAccountClient{
		registerURL:  cfg.RegisterURL,
		partnerToken: cfg.PartnerToken,
		httpClient:   &http.Client{Timeout: 30 * time.Second},
	}
	for _, opt := range opts {
		opt(client)
	}
	return client, nil
}

func (c *PartnerAccountClient) Register(ctx context.Context, domain string) error {
	payload, err := json.Marshal(map[string]string{"domain": domain})
	if err != nil {
		return fmt.Errorf("marshal register payload: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.registerURL, bytes.NewReader(payload))
	if err != nil {
		return fmt.Errorf("create register request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+c.partnerToken)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("request partner register: %w", err)
	}
	defer resp.Body.Close()

	switch resp.StatusCode {
	case http.StatusOK, http.StatusCreated, http.StatusAccepted, http.StatusNoContent:
		return nil
	case http.StatusUnauthorized:
		return ErrUnauthorized
	default:
		body, _ := io.ReadAll(resp.Body)
		return &APIError{StatusCode: resp.StatusCode, Body: string(body)}
	}
}
