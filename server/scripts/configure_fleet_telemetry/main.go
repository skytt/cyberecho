package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strconv"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/skytt/cyberecho/server/internal/config"
	"github.com/skytt/cyberecho/server/internal/crypto"
	"github.com/skytt/cyberecho/server/internal/repository"
	"github.com/skytt/cyberecho/server/internal/service"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintf(os.Stderr, "Usage: %s <car_id>\n", os.Args[0])
		os.Exit(1)
	}
	carID, err := strconv.ParseInt(os.Args[1], 10, 64)
	if err != nil {
		fmt.Fprintf(os.Stderr, "invalid car_id: %s\n", os.Args[1])
		os.Exit(1)
	}

	cfgPath := os.Getenv("CONFIG_PATH")
	if cfgPath == "" {
		cfgPath = "config/config.yaml"
	}

	cfg, err := config.Load(cfgPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "load config: %v\n", err)
		os.Exit(1)
	}

	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelDebug}))
	slog.SetDefault(logger)

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	pool, err := pgxpool.New(ctx, cfg.Database.DSN())
	if err != nil {
		fmt.Fprintf(os.Stderr, "connect db: %v\n", err)
		os.Exit(1)
	}
	defer pool.Close()

	encKey, err := crypto.ParseKey(cfg.EncryptionKey)
	if err != nil {
		fmt.Fprintf(os.Stderr, "invalid encryption key: %v\n", err)
		os.Exit(1)
	}

	repo := repository.New(pool)

	// Find the owner of this car.
	var userID int64
	err = pool.QueryRow(ctx,
		`SELECT user_id FROM user_cars WHERE car_id = $1 LIMIT 1`, carID,
	).Scan(&userID)
	if err != nil {
		fmt.Fprintf(os.Stderr, "find car owner for car_id=%d: %v\n", carID, err)
		os.Exit(1)
	}
	slog.Info("found car owner", "car_id", carID, "user_id", userID)

	authSvc := service.NewAuthService(repo, pool, nil, "", encKey, cfg.TeslaOAuth.BaseURL, cfg.TeslaFleet, cfg.Telemetry)

	result, err := authSvc.ConfigureFleetTelemetry(ctx, userID, carID)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			fmt.Fprintf(os.Stderr, "timeout configuring fleet telemetry\n")
		} else {
			fmt.Fprintf(os.Stderr, "configure fleet telemetry: %v\n", err)
		}
		os.Exit(1)
	}

	slog.Info("fleet telemetry configured",
		"car_id", carID,
		"use_fleet_telemetry", result.UseFleetTelemetry,
		"telemetry_endpoint", result.TelemetryEndpoint,
	)
	fmt.Println("Done. Collector will restart automatically.")
}
