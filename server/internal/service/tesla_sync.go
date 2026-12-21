package service

import (
	"context"
	"errors"
	"fmt"

	"github.com/skytt/cyberecho/server/internal/crypto"
	"github.com/skytt/cyberecho/server/internal/model"
	"github.com/skytt/cyberecho/server/internal/tesla"
)

type SyncVehiclesResult struct {
	Cars []model.Car `json:"cars"`
}

// SyncVehicles refreshes the vehicle list from Tesla for a given user.
// It reuses the stored credential, refreshing the token if expired.
func (s *AuthService) SyncVehicles(ctx context.Context, userID int64) (*SyncVehiclesResult, error) {
	cred, err := s.repo.GetTeslaCredential(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("load tesla credential: %w", err)
	}

	accessToken, err := crypto.Decrypt(s.encKey, cred.AccessTokenEnc)
	if err != nil {
		return nil, fmt.Errorf("decrypt access token: %w", err)
	}
	refreshToken, err := crypto.Decrypt(s.encKey, cred.RefreshTokenEnc)
	if err != nil {
		return nil, fmt.Errorf("decrypt refresh token: %w", err)
	}

	apiType := tesla.APITypeFleet
	api, err := s.newTeslaAPI(apiType, cred.Region, string(accessToken))
	if err != nil {
		return nil, err
	}

	vehicles, err := api.ListVehicles(ctx)
	if errors.Is(err, tesla.ErrUnauthorized) {
		tok, refreshErr := api.RefreshToken(ctx, string(refreshToken))
		if refreshErr != nil {
			return nil, fmt.Errorf("refresh tesla token: %w", refreshErr)
		}
		if err := s.saveTeslaCredentialTokens(ctx, cred.ID, tok); err != nil {
			return nil, err
		}
		api.SetToken(tok.AccessToken)
		vehicles, err = api.ListVehicles(ctx)
	}
	if err != nil {
		return nil, fmt.Errorf("list vehicles: %w", err)
	}

	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin tx: %w", err)
	}
	defer tx.Rollback(ctx)
	repoTx := s.repo.WithTx(tx)

	existingCars, err := repoTx.GetUserCars(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("get existing cars: %w", err)
	}
	hasActive := false
	for _, c := range existingCars {
		if uc, ucErr := repoTx.GetActiveUserCar(ctx, userID); ucErr == nil && uc.CarID == c.ID {
			hasActive = true
			break
		}
	}

	cars := make([]model.Car, 0, len(vehicles))
	for i, v := range vehicles {
		car, err := repoTx.UpsertCar(ctx, &model.Car{
			EID:     v.ID,
			VID:     v.VehicleID,
			VIN:     v.VIN,
			Name:    v.DisplayName,
			APIType: apiType,
		})
		if err != nil {
			return nil, fmt.Errorf("upsert car %s: %w", v.VIN, err)
		}
		if err := repoTx.LinkUserCar(ctx, userID, car.ID); err != nil {
			return nil, fmt.Errorf("link car: %w", err)
		}
		if !hasActive && i == 0 {
			if err := repoTx.SetActiveCar(ctx, userID, car.ID); err != nil {
				return nil, fmt.Errorf("set active car: %w", err)
			}
		}
		if err := repoTx.NotifyCollector(ctx, "start", car.ID); err != nil {
			return nil, fmt.Errorf("notify collector: %w", err)
		}
		cars = append(cars, *car)
	}

	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit sync tx: %w", err)
	}
	return &SyncVehiclesResult{Cars: cars}, nil
}

// HasTeslaCredential checks whether the user has bound a Tesla account.
func (s *AuthService) HasTeslaCredential(ctx context.Context, userID int64) (bool, error) {
	return s.repo.HasTeslaCredential(ctx, userID)
}
