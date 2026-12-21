package service

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/skytt/cyberecho/server/internal/crypto"
	"github.com/skytt/cyberecho/server/internal/model"
	"github.com/skytt/cyberecho/server/internal/tesla"
)

const teslaBindSessionTTL = 10 * time.Minute

type CreateTeslaBindSessionResult struct {
	SessionID string
	BindURL   string
	ExpiresAt time.Time
}

type TeslaBindSessionStatusResult struct {
	SessionID    string
	Status       string
	Region       string
	CarsCount    int
	ExpiresAt    time.Time
	CompletedAt  *time.Time
	ErrorCode    *string
	ErrorMessage *string
}

type TeslaBindCallbackResult struct {
	HTTPStatus int
	Title      string
	Message    string
	Success    bool
}

// CreateTeslaBindSession creates a bind session and returns Tesla's authorization URL directly.
func (s *AuthService) CreateTeslaBindSession(
	ctx context.Context,
	userID int64,
	region string,
) (*CreateTeslaBindSessionResult, error) {
	region = normalizeTeslaRegion(region)
	redirectURI := s.callbackURL(region)
	if redirectURI == "" {
		return nil, fmt.Errorf("tesla oauth base_url 未配置")
	}
	if _, err := tesla.EndpointsForRegion(region); err != nil {
		return nil, err
	}

	sessionID, err := randomToken("tbs_", 18)
	if err != nil {
		return nil, fmt.Errorf("generate session id: %w", err)
	}
	state, err := randomToken("", 24)
	if err != nil {
		return nil, fmt.Errorf("generate state: %w", err)
	}
	codeVerifier, err := randomToken("", 32)
	if err != nil {
		return nil, fmt.Errorf("generate code verifier: %w", err)
	}

	expiresAt := time.Now().Add(teslaBindSessionTTL)
	session := &model.TeslaBindSession{
		SessionID:    sessionID,
		UserID:       userID,
		Region:       region,
		Status:       model.TeslaBindSessionStatusAuthorizing,
		State:        &state,
		CodeVerifier: &codeVerifier,
		RedirectURI:  &redirectURI,
		ExpiresAt:    expiresAt,
	}
	if err := s.repo.CreateTeslaBindSession(ctx, session); err != nil {
		return nil, fmt.Errorf("create bind session: %w", err)
	}

	api, err := s.newTeslaOAuthAPI(tesla.APITypeFleet, region, "")
	if err != nil {
		return nil, err
	}

	return &CreateTeslaBindSessionResult{
		SessionID: sessionID,
		BindURL:   api.AuthorizationURL(redirectURI, state, codeVerifier),
		ExpiresAt: expiresAt,
	}, nil
}

// GetTeslaBindSessionStatus returns the latest bind session status for the user.
func (s *AuthService) GetTeslaBindSessionStatus(
	ctx context.Context,
	userID int64,
	sessionID string,
) (*TeslaBindSessionStatusResult, error) {
	session, err := s.repo.GetTeslaBindSessionForUser(ctx, userID, sessionID)
	if err != nil {
		return nil, fmt.Errorf("get bind session: %w", err)
	}
	if _, err := s.expireTeslaBindSessionIfNeeded(ctx, session); err != nil {
		return nil, err
	}

	return &TeslaBindSessionStatusResult{
		SessionID:    session.SessionID,
		Status:       session.Status,
		Region:       session.Region,
		CarsCount:    session.CarsCount,
		ExpiresAt:    session.ExpiresAt,
		CompletedAt:  session.CompletedAt,
		ErrorCode:    session.ErrorCode,
		ErrorMessage: session.ErrorMessage,
	}, nil
}

// HandleTeslaBindCallback completes the bind session after Tesla redirects back.
func (s *AuthService) HandleTeslaBindCallback(
	ctx context.Context,
	state, code, oauthErr, oauthErrDesc string,
) (*TeslaBindCallbackResult, error) {
	session, err := s.loadTeslaBindSessionByState(ctx, state)
	if err != nil {
		return callbackResultError("绑定失败", err.Error()), nil
	}
	if session.IsFinal() {
		return callbackResultForSession(session), nil
	}
	if _, err := s.expireTeslaBindSessionIfNeeded(ctx, session); err != nil {
		return nil, err
	}
	if session.IsFinal() {
		return callbackResultForSession(session), nil
	}

	if oauthErr != "" {
		message := firstNonEmpty(oauthErrDesc, oauthErr)
		return s.failTeslaBindSession(ctx, session, "oauth_denied", message)
	}
	if code == "" {
		return s.failTeslaBindSession(ctx, session, "missing_code", "Tesla 未返回授权码，请返回小程序重试")
	}
	if session.CodeVerifier == nil || session.RedirectURI == nil {
		return s.failTeslaBindSession(ctx, session, "session_invalid", "绑定会话缺少授权上下文，请返回小程序重新发起绑定")
	}
	if err := s.repo.MarkTeslaBindSessionBinding(ctx, session.ID); err != nil {
		return nil, fmt.Errorf("mark bind session binding: %w", err)
	}
	session.Status = model.TeslaBindSessionStatusBinding

	api, err := s.newTeslaOAuthAPI(tesla.APITypeFleet, session.Region, "")
	if err != nil {
		return s.failTeslaBindSession(ctx, session, "invalid_region", err.Error())
	}
	tok, err := api.ExchangeCode(ctx, code, *session.RedirectURI, *session.CodeVerifier)
	if err != nil {
		return s.failTeslaBindSession(ctx, session, "token_exchange_failed", err.Error())
	}

	result, err := s.bindTeslaWithAuthToken(ctx, session.UserID, session.Region, tesla.APITypeFleet, tok, &session.ID)
	if err != nil {
		return s.failTeslaBindSession(ctx, session, "bind_failed", err.Error())
	}
	session.Status = model.TeslaBindSessionStatusSucceeded
	session.CarsCount = len(result.Cars)
	now := time.Now()
	session.CompletedAt = &now
	session.ErrorCode = nil
	session.ErrorMessage = nil
	return callbackResultForSession(session), nil
}

func (s *AuthService) bindTeslaWithAuthToken(
	ctx context.Context,
	userID int64,
	region string,
	apiType string,
	tok *tesla.AuthToken,
	bindSessionID *int64,
) (*BindTeslaResult, error) {
	if tok == nil {
		return nil, fmt.Errorf("tesla token is nil")
	}
	if tok.RefreshToken == "" {
		return nil, fmt.Errorf("tesla refresh token is empty")
	}

	api, err := s.newTeslaAPI(apiType, region, tok.AccessToken)
	if err != nil {
		return nil, err
	}
	vehicles, err := api.ListVehicles(ctx)
	if err != nil {
		return nil, fmt.Errorf("list vehicles: %w", err)
	}

	accessEnc, err := crypto.Encrypt(s.encKey, []byte(tok.AccessToken))
	if err != nil {
		return nil, fmt.Errorf("encrypt access token: %w", err)
	}
	refreshEnc, err := crypto.Encrypt(s.encKey, []byte(tok.RefreshToken))
	if err != nil {
		return nil, fmt.Errorf("encrypt refresh token: %w", err)
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback(ctx)
	repoTx := s.repo.WithTx(tx)

	cred := &model.TeslaCredential{
		UserID:          userID,
		AccessTokenEnc:  accessEnc,
		RefreshTokenEnc: refreshEnc,
		ExpiresAt:       tok.ExpiresAt,
		Region:          region,
	}
	if err := repoTx.UpsertTeslaCredential(ctx, cred); err != nil {
		return nil, fmt.Errorf("save credentials: %w", err)
	}

	cars := make([]model.Car, 0, len(vehicles))
	for i, v := range vehicles {
		car, err := repoTx.UpsertCar(ctx, &model.Car{
			EID:     v.ID,
			VID:     v.VehicleID,
			VIN:     v.VIN,
			Name:    v.DisplayName,
			APIType: tesla.DefaultAPIType(apiType),
		})
		if err != nil {
			return nil, fmt.Errorf("upsert car %s: %w", v.VIN, err)
		}
		if err := repoTx.LinkUserCar(ctx, userID, car.ID); err != nil {
			return nil, fmt.Errorf("link car: %w", err)
		}
		if i == 0 {
			if err := repoTx.SetActiveCar(ctx, userID, car.ID); err != nil {
				return nil, fmt.Errorf("set active car: %w", err)
			}
		}
		if err := repoTx.NotifyCollector(ctx, "start", car.ID); err != nil {
			return nil, fmt.Errorf("notify collector: %w", err)
		}
		cars = append(cars, *car)
	}

	if bindSessionID != nil {
		if err := repoTx.MarkTeslaBindSessionSucceeded(ctx, *bindSessionID, len(cars)); err != nil {
			return nil, fmt.Errorf("mark bind session succeeded: %w", err)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit bind tx: %w", err)
	}
	return &BindTeslaResult{Cars: cars}, nil
}

func (s *AuthService) expireTeslaBindSessionIfNeeded(
	ctx context.Context,
	session *model.TeslaBindSession,
) (*model.TeslaBindSession, error) {
	if session == nil || session.IsFinal() || time.Now().Before(session.ExpiresAt) {
		return session, nil
	}
	if err := s.repo.MarkTeslaBindSessionExpired(ctx, session.ID); err != nil {
		return nil, fmt.Errorf("expire bind session: %w", err)
	}
	session.Status = model.TeslaBindSessionStatusExpired
	now := time.Now()
	session.CompletedAt = &now
	return session, nil
}

func (s *AuthService) failTeslaBindSession(
	ctx context.Context,
	session *model.TeslaBindSession,
	code string,
	message string,
) (*TeslaBindCallbackResult, error) {
	if err := s.repo.MarkTeslaBindSessionFailed(ctx, session.ID, code, message); err != nil {
		return nil, fmt.Errorf("mark bind session failed: %w", err)
	}
	session.Status = model.TeslaBindSessionStatusFailed
	session.ErrorCode = &code
	session.ErrorMessage = &message
	now := time.Now()
	session.CompletedAt = &now
	return callbackResultForSession(session), nil
}

func (s *AuthService) loadTeslaBindSessionByState(
	ctx context.Context,
	state string,
) (*model.TeslaBindSession, error) {
	state = strings.TrimSpace(state)
	if state == "" {
		return nil, fmt.Errorf("缺少 state，请返回小程序重新发起绑定")
	}
	session, err := s.repo.GetTeslaBindSessionByState(ctx, state)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, fmt.Errorf("绑定会话不存在或已失效，请返回小程序重新发起绑定")
		}
		return nil, fmt.Errorf("load bind session: %w", err)
	}
	return session, nil
}

func (s *AuthService) newTeslaAPI(apiType, region, accessToken string) (tesla.API, error) {
	return tesla.NewAPI(apiType, region, accessToken, s.fleet)
}

func (s *AuthService) newTeslaOAuthAPI(apiType, region, accessToken string) (tesla.OAuthAPI, error) {
	return tesla.NewOAuthAPI(apiType, region, accessToken, s.fleet)
}

func (s *AuthService) bindBaseURL(region string) string {
	if cfg, err := s.fleet.ForRegion(region); err == nil {
		if baseURL := strings.TrimRight(strings.TrimSpace(cfg.BaseURL), "/"); baseURL != "" {
			return baseURL
		}
	}
	return s.baseURL
}

func (s *AuthService) callbackURL(region string) string {
	baseURL := s.bindBaseURL(region)
	if baseURL == "" {
		return ""
	}
	return baseURL + "/oauth/tesla/callback"
}

func randomToken(prefix string, n int) (string, error) {
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return prefix + base64.RawURLEncoding.EncodeToString(buf), nil
}

func normalizeTeslaRegion(region string) string {
	region = strings.ToLower(strings.TrimSpace(region))
	if region == "" {
		return "cn"
	}
	return region
}

func callbackResultForSession(session *model.TeslaBindSession) *TeslaBindCallbackResult {
	switch session.Status {
	case model.TeslaBindSessionStatusSucceeded:
		return &TeslaBindCallbackResult{
			HTTPStatus: 200,
			Title:      "Tesla 账号绑定成功",
			Message:    fmt.Sprintf("已同步 %d 台车辆，请返回小程序后点击“我已完成绑定”。", session.CarsCount),
			Success:    true,
		}
	case model.TeslaBindSessionStatusExpired:
		return callbackResultError("绑定链接已过期", "请返回小程序重新发起绑定。")
	case model.TeslaBindSessionStatusFailed:
		message := "绑定失败，请返回小程序查看详情或重新发起绑定。"
		if session.ErrorMessage != nil && *session.ErrorMessage != "" {
			message = *session.ErrorMessage
		}
		return callbackResultError("Tesla 账号绑定失败", message)
	default:
		return callbackResultError("绑定处理中", "正在完成绑定，请稍后返回小程序点击“我已完成绑定”。")
	}
}

func callbackResultError(title, message string) *TeslaBindCallbackResult {
	return &TeslaBindCallbackResult{
		HTTPStatus: 400,
		Title:      title,
		Message:    message,
	}
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}
