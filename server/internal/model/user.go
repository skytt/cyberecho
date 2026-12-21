package model

import "time"

type User struct {
	ID            int64     `json:"id" db:"id"`
	WechatOpenID  string    `json:"-" db:"wechat_openid"`
	WechatUnionID *string   `json:"-" db:"wechat_unionid"`
	Nickname      string    `json:"nickname" db:"nickname"`
	AvatarURL     string    `json:"avatar_url" db:"avatar_url"`
	Phone         *string   `json:"phone,omitempty" db:"phone"`
	CreatedAt     time.Time `json:"created_at" db:"created_at"`
	UpdatedAt     time.Time `json:"updated_at" db:"updated_at"`
}

type UserCar struct {
	UserID    int64     `json:"user_id" db:"user_id"`
	CarID     int64     `json:"car_id" db:"car_id"`
	IsActive  bool      `json:"is_active" db:"is_active"`
	CreatedAt time.Time `json:"created_at" db:"created_at"`
}

type TeslaCredential struct {
	ID              int64     `json:"id" db:"id"`
	UserID          int64     `json:"user_id" db:"user_id"`
	AccessTokenEnc  []byte    `json:"-" db:"access_token_enc"`
	RefreshTokenEnc []byte    `json:"-" db:"refresh_token_enc"`
	ExpiresAt       time.Time `json:"expires_at" db:"expires_at"`
	Region          string    `json:"region" db:"region"`
	CreatedAt       time.Time `json:"created_at" db:"created_at"`
	UpdatedAt       time.Time `json:"updated_at" db:"updated_at"`
}
