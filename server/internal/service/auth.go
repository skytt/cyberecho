package service

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/skytt/cyberecho/server/internal/config"
	"github.com/skytt/cyberecho/server/internal/middleware"
	"github.com/skytt/cyberecho/server/internal/model"
	"github.com/skytt/cyberecho/server/internal/repository"
	"github.com/skytt/cyberecho/server/internal/tesla"
	"github.com/skytt/cyberecho/server/internal/wechat"
)

type AuthService struct {
	repo      *repository.Repo
	pool      *pgxpool.Pool
	wc        *wechat.Client
	jwtSecret string
	encKey    []byte
	baseURL   string
	fleet     tesla.FleetConfig
	telemetry config.TelemetryConfig
}

// NewAuthService creates the auth service used by the API binary.
func NewAuthService(
	repo *repository.Repo,
	pool *pgxpool.Pool,
	wc *wechat.Client,
	jwtSecret string,
	encKey []byte,
	baseURL string,
	fleet tesla.FleetConfig,
	telemetry config.TelemetryConfig,
) *AuthService {
	return &AuthService{
		repo:      repo,
		pool:      pool,
		wc:        wc,
		jwtSecret: jwtSecret,
		encKey:    encKey,
		baseURL:   strings.TrimRight(baseURL, "/"),
		fleet:     fleet,
		telemetry: telemetry,
	}
}

type LoginResult struct {
	Token string      `json:"token"`
	User  *model.User `json:"user"`
}

func (s *AuthService) WechatLogin(ctx context.Context, code string) (*LoginResult, error) {
	sess, err := s.wc.Code2Session(ctx, code)
	if err != nil {
		return nil, fmt.Errorf("wechat login: %w", err)
	}

	user, err := s.repo.FindOrCreateUser(ctx, sess.OpenID)
	if err != nil {
		return nil, fmt.Errorf("find/create user: %w", err)
	}

	token, err := middleware.SignToken(s.jwtSecret, user.ID)
	if err != nil {
		return nil, fmt.Errorf("sign jwt: %w", err)
	}

	return &LoginResult{Token: token, User: user}, nil
}

func (s *AuthService) RefreshJWT(userID int64) (string, error) {
	return middleware.SignToken(s.jwtSecret, userID)
}

type BindTeslaResult struct {
	Cars []model.Car `json:"cars"`
}

// BindTeslaWithRefreshToken binds vehicles via Owner API using a refresh token.
// Not exposed as an HTTP endpoint; intended for CLI/script fallback only.
func (s *AuthService) BindTeslaWithRefreshToken(ctx context.Context, userID int64, refreshToken, region string) (*BindTeslaResult, error) {
	region = normalizeTeslaRegion(region)
	api, err := s.newTeslaAPI(tesla.APITypeOwner, region, "")
	if err != nil {
		return nil, err
	}
	tok, err := api.RefreshToken(ctx, refreshToken)
	if err != nil {
		return nil, fmt.Errorf("validate tesla token: %w", err)
	}
	return s.bindTeslaWithAuthToken(ctx, userID, region, tesla.APITypeOwner, tok, nil)
}
