package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/skytt/cyberecho/server/internal/collector"
	"github.com/skytt/cyberecho/server/internal/config"
	"github.com/skytt/cyberecho/server/internal/crypto"
	"github.com/skytt/cyberecho/server/internal/geocoding"
	"github.com/skytt/cyberecho/server/internal/telemetry"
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

	geocoder := geocoding.BuildGeocoder(cfg.Geocoding.AmapKey, cfg.Geocoding.TencentKey, logger)

	mgr := collector.NewManager(pool, encKey, geocoder, logger, cfg.TeslaFleet)

	if err := mgr.Start(ctx); err != nil {
		slog.Error("failed to start manager", "error", err)
		os.Exit(1)
	}
	slog.Info("collector started")

	// Start embedded Fleet Telemetry WebSocket server if configured.
	var telemetrySrv *http.Server
	if cfg.Telemetry.Port > 0 {
		tlsCfg, err := telemetry.BuildTLSConfig(
			cfg.Telemetry.ServerCertFile,
			cfg.Telemetry.ServerKeyFile,
			cfg.Telemetry.ClientCAFile,
			cfg.Telemetry.RequireClientCert,
		)
		if err != nil {
			slog.Error("invalid telemetry tls config", "error", err)
			os.Exit(1)
		}

		handler := telemetry.NewHandler(mgr.TelemetryEventHandler(), logger)
		telemetrySrv = &http.Server{
			Addr:              telemetry.ListenAddr(cfg.Telemetry.Port),
			Handler:           handler,
			ReadHeaderTimeout: 10 * time.Second,
			TLSConfig:         tlsCfg,
		}
		go func() {
			slog.Info("telemetry server listening", "addr", telemetrySrv.Addr, "tls", tlsCfg != nil)
			var serveErr error
			if tlsCfg != nil {
				serveErr = telemetrySrv.ListenAndServeTLS("", "")
			} else {
				serveErr = telemetrySrv.ListenAndServe()
			}
			if serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
				slog.Error("telemetry server failed", "error", serveErr)
				cancel()
			}
		}()
	}

	<-ctx.Done()
	slog.Info("collector shutting down")

	if telemetrySrv != nil {
		shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer shutdownCancel()
		if err := telemetrySrv.Shutdown(shutdownCtx); err != nil {
			slog.Error("telemetry shutdown failed", "error", err)
		}
	}

	mgr.Stop()
}
