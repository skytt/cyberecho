package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/cloudwego/hertz/pkg/app"
	"github.com/cloudwego/hertz/pkg/app/server"
	"github.com/cloudwego/hertz/pkg/common/utils"
	"github.com/cloudwego/hertz/pkg/protocol/consts"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/skytt/cyberecho/server/biz/deps"
	authhandler "github.com/skytt/cyberecho/server/biz/handler/auth"
	router "github.com/skytt/cyberecho/server/biz/router"
	"github.com/skytt/cyberecho/server/internal/config"
	"github.com/skytt/cyberecho/server/internal/crypto"
	"github.com/skytt/cyberecho/server/internal/repository"
	"github.com/skytt/cyberecho/server/internal/service"
	"github.com/skytt/cyberecho/server/internal/wechat"
)

func main() {
	cfgPath := os.Getenv("CONFIG_PATH")
	if cfgPath == "" {
		cfgPath = "config/config.yaml"
	}

	cfg, err := config.Load(cfgPath)
	if err != nil {
		slog.Error("failed to load config", "path", cfgPath, "error", err)
		os.Exit(1)
	}

	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: cfg.SlogLevel()}))
	slog.SetDefault(logger)

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	pool, err := pgxpool.New(ctx, cfg.Database.DSN())
	if err != nil {
		slog.Error("failed to connect to database", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	if err := pool.Ping(ctx); err != nil {
		slog.Error("failed to ping database", "error", err)
		os.Exit(1)
	}
	slog.Info("database connected")

	encKey, err := crypto.ParseKey(cfg.EncryptionKey)
	if err != nil {
		slog.Error("invalid encryption key", "error", err)
		os.Exit(1)
	}

	repo := repository.New(pool)
	wc := wechat.NewClient(cfg.Wechat.AppID, cfg.Wechat.AppSecret)
	authSvc := service.NewAuthService(repo, pool, wc, cfg.JWTSecret, encKey, cfg.TeslaOAuth.BaseURL, cfg.TeslaFleet, cfg.Telemetry)

	deps.Init(repo, authSvc, cfg.JWTSecret)

	h := server.Default(server.WithHostPorts(fmt.Sprintf(":%d", cfg.HTTP.Port)))

	h.GET("/health", func(ctx context.Context, c *app.RequestContext) {
		c.JSON(consts.StatusOK, utils.H{"status": "ok"})
	})
	h.GET("/.well-known/appspecific/com.tesla.3p.public-key.pem", authhandler.TeslaFleetPublicKey)

	router.GeneratedRegister(h)

	h.Spin()
}
