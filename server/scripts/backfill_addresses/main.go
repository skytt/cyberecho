package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/skytt/cyberecho/server/internal/config"
	"github.com/skytt/cyberecho/server/internal/geocoding"
	"github.com/skytt/cyberecho/server/internal/repository"
)

func main() {
	cfgPath := flag.String("config", "config/config.yaml", "config file path")
	dryRun := flag.Bool("dry-run", false, "print what would be done without writing")
	sleepMs := flag.Int("sleep", 200, "ms to sleep between API calls (rate limit)")
	flag.Parse()

	cfg, err := config.Load(*cfgPath)
	if err != nil {
		slog.Error("load config", "error", err)
		os.Exit(1)
	}

	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))

	geo := geocoding.BuildGeocoder(cfg.Geocoding.AmapKey, cfg.Geocoding.TencentKey, logger)
	if geo == nil {
		slog.Error("no geocoding API keys configured")
		os.Exit(1)
	}

	ctx := context.Background()
	pool, err := pgxpool.New(ctx, cfg.Database.DSN())
	if err != nil {
		slog.Error("connect db", "error", err)
		os.Exit(1)
	}
	defer pool.Close()

	repo := repository.New(pool)
	sleep := time.Duration(*sleepMs) * time.Millisecond

	drivesFilled, drivesSkipped := backfillDrives(ctx, repo, geo, logger, *dryRun, sleep)
	chargesFilled, chargesSkipped := backfillCharges(ctx, repo, geo, logger, *dryRun, sleep)

	logger.Info("backfill complete",
		"drives_filled", drivesFilled, "drives_skipped", drivesSkipped,
		"charges_filled", chargesFilled, "charges_skipped", chargesSkipped)
}

func backfillDrives(ctx context.Context, repo *repository.Repo, geo geocoding.Geocoder, log *slog.Logger, dryRun bool, sleep time.Duration) (filled, skipped int) {
	drives, err := repo.DrivesWithoutAddress(ctx)
	if err != nil {
		log.Error("query drives", "error", err)
		return
	}

	for _, d := range drives {
		startID := resolveAddress(ctx, geo, repo, log, d.StartLat, d.StartLng, sleep)
		endID := resolveAddress(ctx, geo, repo, log, d.EndLat, d.EndLng, sleep)

		if startID == nil && endID == nil {
			skipped++
			continue
		}

		if dryRun {
			log.Info("[dry-run] would geocode drive", "id", d.DriveID,
				"start", fmt.Sprintf("%.4f,%.4f", d.StartLat, d.StartLng),
				"end", fmt.Sprintf("%.4f,%.4f", d.EndLat, d.EndLng),
				"start_id", startID, "end_id", endID,
			)
			filled++
			continue
		}

		if err := repo.SetDriveAddresses(ctx, d.DriveID, startID, endID); err != nil {
			log.Error("set drive addr", "id", d.DriveID, "error", err)
			skipped++
			continue
		}
		filled++
		log.Info("filled drive address", "id", d.DriveID)
	}
	return
}

func backfillCharges(ctx context.Context, repo *repository.Repo, geo geocoding.Geocoder, log *slog.Logger, dryRun bool, sleep time.Duration) (filled, skipped int) {
	charges, err := repo.ChargingProcessesWithoutAddress(ctx)
	if err != nil {
		log.Error("query charges", "error", err)
		return
	}

	for _, c := range charges {
		if dryRun {
			log.Info("[dry-run] would geocode charge", "id", c.ChargingProcessID,
				"location", fmt.Sprintf("%.4f,%.4f", c.Lat, c.Lng))
			filled++
			continue
		}

		addrID := resolveAddress(ctx, geo, repo, log, c.Lat, c.Lng, sleep)
		if addrID == nil {
			skipped++
			continue
		}
		if err := repo.SetChargingProcessAddress(ctx, c.ChargingProcessID, *addrID); err != nil {
			log.Error("set charge addr", "id", c.ChargingProcessID, "error", err)
			skipped++
			continue
		}
		filled++
		log.Info("filled charge address", "id", c.ChargingProcessID)
	}
	return
}

func resolveAddress(ctx context.Context, geo geocoding.Geocoder, repo *repository.Repo, log *slog.Logger, lat, lng float64, sleep time.Duration) *int64 {
	if geocoding.IsNearZero(lat, lng) {
		return nil
	}

	if existing, err := repo.FindAddressByCoords(ctx, lat, lng); err == nil && existing > 0 {
		return &existing
	}

	time.Sleep(sleep)

	addr, err := geo.ReverseGeocode(ctx, lat, lng)
	if err != nil {
		log.Warn("geocode failed", "lat", lat, "lng", lng, "error", err)
		return nil
	}

	id, err := repo.UpsertAddress(ctx, addr.ToModel(lat, lng))
	if err != nil {
		log.Warn("upsert address failed", "error", err)
		return nil
	}
	return &id
}
