package repository

import (
	"context"
	"time"

	"github.com/skytt/cyberecho/server/internal/model"
)

func (r *Repo) FindOrCreateUser(ctx context.Context, openID string) (*model.User, error) {
	var u model.User
	err := r.db.QueryRow(ctx, `
		INSERT INTO users (wechat_openid)
		VALUES ($1)
		ON CONFLICT (wechat_openid) DO UPDATE SET updated_at = NOW()
		RETURNING id, wechat_openid, wechat_unionid, nickname, avatar_url, phone, created_at, updated_at`,
		openID,
	).Scan(&u.ID, &u.WechatOpenID, &u.WechatUnionID, &u.Nickname, &u.AvatarURL, &u.Phone, &u.CreatedAt, &u.UpdatedAt)
	return &u, err
}

func (r *Repo) GetUser(ctx context.Context, id int64) (*model.User, error) {
	var u model.User
	err := r.db.QueryRow(ctx, `
		SELECT id, wechat_openid, wechat_unionid, nickname, avatar_url, phone, created_at, updated_at
		FROM users WHERE id = $1`, id,
	).Scan(&u.ID, &u.WechatOpenID, &u.WechatUnionID, &u.Nickname, &u.AvatarURL, &u.Phone, &u.CreatedAt, &u.UpdatedAt)
	return &u, err
}

func (r *Repo) GetUserCars(ctx context.Context, userID int64) ([]model.Car, error) {
	rows, err := r.db.Query(ctx, `
		SELECT c.id, c.eid, c.vid, c.vin, c.name, c.model,
		       c.trim_badging, c.marketing_name, c.exterior_color,
		       c.wheel_type, c.spoiler_type, c.efficiency, c.api_type
		FROM cars c
		JOIN user_cars uc ON uc.car_id = c.id
		WHERE uc.user_id = $1
		ORDER BY c.id`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var cars []model.Car
	for rows.Next() {
		var c model.Car
		if err := rows.Scan(&c.ID, &c.EID, &c.VID, &c.VIN, &c.Name, &c.Model,
			&c.TrimBadging, &c.MarketingName, &c.ExteriorColor,
			&c.WheelType, &c.SpoilerType, &c.Efficiency, &c.APIType); err != nil {
			return nil, err
		}
		cars = append(cars, c)
	}
	return cars, rows.Err()
}

func (r *Repo) GetActiveUserCar(ctx context.Context, userID int64) (*model.UserCar, error) {
	var uc model.UserCar
	err := r.db.QueryRow(ctx, `
		SELECT user_id, car_id, is_active, created_at
		FROM user_cars WHERE user_id = $1 AND is_active = true`, userID,
	).Scan(&uc.UserID, &uc.CarID, &uc.IsActive, &uc.CreatedAt)
	return &uc, err
}

func (r *Repo) SetActiveCar(ctx context.Context, userID, carID int64) error {
	_, err := r.db.Exec(ctx, `UPDATE user_cars SET is_active = false WHERE user_id = $1`, userID)
	if err != nil {
		return err
	}
	_, err = r.db.Exec(ctx, `
		UPDATE user_cars SET is_active = true WHERE user_id = $1 AND car_id = $2`, userID, carID)
	return err
}

func (r *Repo) LinkUserCar(ctx context.Context, userID, carID int64) error {
	_, err := r.db.Exec(ctx, `
		INSERT INTO user_cars (user_id, car_id, is_active)
		VALUES ($1, $2, false)
		ON CONFLICT (user_id, car_id) DO NOTHING`, userID, carID)
	return err
}

func (r *Repo) UpsertTeslaCredential(ctx context.Context, cred *model.TeslaCredential) error {
	_, err := r.db.Exec(ctx, `
		INSERT INTO tesla_credentials (user_id, access_token_enc, refresh_token_enc, expires_at, region)
		VALUES ($1, $2, $3, $4, $5)
		ON CONFLICT (user_id) DO UPDATE SET
			access_token_enc = EXCLUDED.access_token_enc,
			refresh_token_enc = EXCLUDED.refresh_token_enc,
			expires_at = EXCLUDED.expires_at,
			region = EXCLUDED.region,
			updated_at = NOW()`,
		cred.UserID, cred.AccessTokenEnc, cred.RefreshTokenEnc, cred.ExpiresAt, cred.Region)
	return err
}

func (r *Repo) GetTeslaCredential(ctx context.Context, userID int64) (*model.TeslaCredential, error) {
	var tc model.TeslaCredential
	err := r.db.QueryRow(ctx, `
		SELECT id, user_id, access_token_enc, refresh_token_enc, expires_at, region, created_at, updated_at
		FROM tesla_credentials WHERE user_id = $1
		ORDER BY updated_at DESC LIMIT 1`, userID,
	).Scan(&tc.ID, &tc.UserID, &tc.AccessTokenEnc, &tc.RefreshTokenEnc, &tc.ExpiresAt, &tc.Region, &tc.CreatedAt, &tc.UpdatedAt)
	return &tc, err
}

func (r *Repo) HasTeslaCredential(ctx context.Context, userID int64) (bool, error) {
	var exists bool
	err := r.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM tesla_credentials WHERE user_id = $1)`, userID).Scan(&exists)
	return exists, err
}

func (r *Repo) UpdateTeslaCredentialTokens(ctx context.Context, credID int64, accessEnc, refreshEnc []byte, expiresAt time.Time) error {
	_, err := r.db.Exec(ctx, `
		UPDATE tesla_credentials
		SET access_token_enc = $2, refresh_token_enc = $3, expires_at = $4, updated_at = NOW()
		WHERE id = $1`, credID, accessEnc, refreshEnc, expiresAt)
	return err
}
