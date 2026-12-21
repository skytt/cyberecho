package middleware

import (
	"context"
	"strings"
	"time"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/protocol/consts"
	"github.com/golang-jwt/jwt/v5"

	"github.com/skytt/cyberecho/server/biz/response"
)

const (
	KeyUserID = "user_id"
	KeyCarID  = "car_id"
)

func UserID(c *app.RequestContext) int64 {
	v, _ := c.Get(KeyUserID)
	uid, _ := v.(int64)
	return uid
}

func CarID(c *app.RequestContext) int64 {
	v, _ := c.Get(KeyCarID)
	cid, _ := v.(int64)
	return cid
}

func Auth(secret string) app.HandlerFunc {
	keyFunc := func(t *jwt.Token) (any, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, jwt.ErrSignatureInvalid
		}
		return []byte(secret), nil
	}

	return func(ctx context.Context, c *app.RequestContext) {
		auth := string(c.GetHeader("Authorization"))
		if !strings.HasPrefix(auth, "Bearer ") {
			response.Error(c, consts.StatusUnauthorized, "缺少认证令牌")
			c.Abort()
			return
		}

		token, err := jwt.Parse(auth[7:], keyFunc)
		if err != nil || !token.Valid {
			response.Error(c, consts.StatusUnauthorized, "无效令牌")
			c.Abort()
			return
		}

		claims, ok := token.Claims.(jwt.MapClaims)
		if !ok {
			response.Error(c, consts.StatusUnauthorized, "无效令牌")
			c.Abort()
			return
		}

		uid, ok := claims[KeyUserID].(float64)
		if !ok || uid == 0 {
			response.Error(c, consts.StatusUnauthorized, "无效令牌")
			c.Abort()
			return
		}

		c.Set(KeyUserID, int64(uid))
		c.Next(ctx)
	}
}

func SignToken(secret string, userID int64) (string, error) {
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, jwt.MapClaims{
		KeyUserID: userID,
		"exp":     time.Now().Add(7 * 24 * time.Hour).Unix(),
		"iat":     time.Now().Unix(),
	})
	return token.SignedString([]byte(secret))
}
