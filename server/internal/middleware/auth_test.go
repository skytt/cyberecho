package middleware

import (
	"context"
	"net/http"
	"testing"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/common/config"
	"github.com/cloudwego/hertz/pkg/common/ut"
	"github.com/cloudwego/hertz/pkg/route"
)

func newTestEngine() *route.Engine {
	opt := config.NewOptions([]config.Option{})
	return route.NewEngine(opt)
}

func TestAuthMiddleware_ValidToken(t *testing.T) {
	secret := "test-secret"
	token, err := SignToken(secret, 42)
	if err != nil {
		t.Fatalf("sign: %v", err)
	}

	var gotUID int64
	r := newTestEngine()
	r.Use(Auth(secret))
	r.GET("/test", func(ctx context.Context, c *app.RequestContext) {
		gotUID = UserID(c)
		c.Status(200)
	})

	w := ut.PerformRequest(r, "GET", "/test", nil, ut.Header{Key: "Authorization", Value: "Bearer " + token})
	resp := w.Result()

	if resp.StatusCode() != 200 {
		t.Fatalf("status: got %d, want 200", resp.StatusCode())
	}
	if gotUID != 42 {
		t.Fatalf("user_id: got %d, want 42", gotUID)
	}
}

func TestAuthMiddleware_MissingToken(t *testing.T) {
	r := newTestEngine()
	r.Use(Auth("secret"))
	r.GET("/test", func(ctx context.Context, c *app.RequestContext) {
		c.Status(200)
	})

	w := ut.PerformRequest(r, "GET", "/test", nil)
	resp := w.Result()

	if resp.StatusCode() != http.StatusUnauthorized {
		t.Fatalf("status: got %d, want 401", resp.StatusCode())
	}
}

func TestAuthMiddleware_InvalidToken(t *testing.T) {
	r := newTestEngine()
	r.Use(Auth("secret"))
	r.GET("/test", func(ctx context.Context, c *app.RequestContext) {
		c.Status(200)
	})

	w := ut.PerformRequest(r, "GET", "/test", nil, ut.Header{Key: "Authorization", Value: "Bearer garbage.token.here"})
	resp := w.Result()

	if resp.StatusCode() != http.StatusUnauthorized {
		t.Fatalf("status: got %d, want 401", resp.StatusCode())
	}
}

func TestAuthMiddleware_WrongSecret(t *testing.T) {
	token, _ := SignToken("real-secret", 1)

	r := newTestEngine()
	r.Use(Auth("wrong-secret"))
	r.GET("/test", func(ctx context.Context, c *app.RequestContext) {
		c.Status(200)
	})

	w := ut.PerformRequest(r, "GET", "/test", nil, ut.Header{Key: "Authorization", Value: "Bearer " + token})
	resp := w.Result()

	if resp.StatusCode() != http.StatusUnauthorized {
		t.Fatalf("status: got %d, want 401", resp.StatusCode())
	}
}

func TestSignToken_Roundtrip(t *testing.T) {
	secret := "roundtrip-secret"
	token, err := SignToken(secret, 99)
	if err != nil {
		t.Fatalf("sign: %v", err)
	}
	if token == "" {
		t.Fatal("empty token")
	}
}
