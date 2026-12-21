// One-shot tool for local testing.
// Seeds a test user and prints a JWT, or binds a Tesla account via Owner API.
//
// Usage:
//
//	go run ./scripts/seed -jwt
//	go run ./scripts/seed -bind -token <tesla_refresh_token> [-region cn] [-user 1]
package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"os"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/skytt/cyberecho/server/internal/config"
	"github.com/skytt/cyberecho/server/internal/crypto"
	"github.com/skytt/cyberecho/server/internal/middleware"
	"github.com/skytt/cyberecho/server/internal/repository"
	"github.com/skytt/cyberecho/server/internal/service"
	"github.com/skytt/cyberecho/server/internal/wechat"
)

func main() {
	jwtMode := flag.Bool("jwt", false, "create test user and print JWT")
	bindMode := flag.Bool("bind", false, "bind Tesla via Owner API refresh token (fallback)")
	token := flag.String("token", "", "Tesla refresh token (for -bind)")
	region := flag.String("region", "cn", "Tesla API region: cn or global")
	userID := flag.Int64("user", 1, "user ID to operate on")
	flag.Parse()

	if !*jwtMode && !*bindMode {
		flag.Usage()
		os.Exit(1)
	}

	cfgPath := os.Getenv("CONFIG_PATH")
	if cfgPath == "" {
		cfgPath = "config/config.yaml"
	}
	cfg, err := config.Load(cfgPath)
	if err != nil {
		log.Fatalf("load config: %v", err)
	}

	ctx := context.Background()
	pool, err := pgxpool.New(ctx, cfg.Database.DSN())
	if err != nil {
		log.Fatalf("connect db: %v", err)
	}
	defer pool.Close()

	repo := repository.New(pool)

	if *jwtMode {
		user, err := repo.FindOrCreateUser(ctx, "seed_local_test")
		if err != nil {
			log.Fatalf("create user: %v", err)
		}
		jwt, err := middleware.SignToken(cfg.JWTSecret, user.ID)
		if err != nil {
			log.Fatalf("sign jwt: %v", err)
		}
		fmt.Println("=== Seed User ===")
		fmt.Printf("User ID:  %d\n", user.ID)
		fmt.Printf("JWT:      %s\n", jwt)
		fmt.Println()
		fmt.Println("Use with curl:")
		fmt.Printf("  curl -H 'Authorization: Bearer %s' http://localhost:%d/api/v1/cars\n", jwt, cfg.HTTP.Port)
		return
	}

	if *bindMode {
		if *token == "" {
			log.Fatal("-token is required for -bind mode")
		}
		encKey, err := crypto.ParseKey(cfg.EncryptionKey)
		if err != nil {
			log.Fatalf("parse encryption key: %v", err)
		}
		wc := wechat.NewClient(cfg.Wechat.AppID, cfg.Wechat.AppSecret)
		authSvc := service.NewAuthService(repo, pool, wc, cfg.JWTSecret, encKey,
			cfg.TeslaOAuth.BaseURL, cfg.TeslaFleet, cfg.Telemetry)

		result, err := authSvc.BindTeslaWithRefreshToken(ctx, *userID, *token, *region)
		if err != nil {
			log.Fatalf("bind tesla: %v", err)
		}
		fmt.Println("=== Bind Tesla (Owner API fallback) ===")
		fmt.Printf("Bound %d car(s) to user %d:\n", len(result.Cars), *userID)
		for _, c := range result.Cars {
			fmt.Printf("  - [%d] %s (%s) VIN=%s api_type=%s\n", c.ID, c.Name, c.Model, c.VIN, c.APIType)
		}
		fmt.Println()
		fmt.Println("Start collector to begin data collection:")
		fmt.Println("  go run ./cmd/collector/")
	}
}
