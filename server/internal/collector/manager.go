package collector

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/skytt/cyberecho/server/internal/crypto"
	"github.com/skytt/cyberecho/server/internal/geocoding"
	"github.com/skytt/cyberecho/server/internal/repository"
	"github.com/skytt/cyberecho/server/internal/telemetry"
	"github.com/skytt/cyberecho/server/internal/tesla"
)

type Manager struct {
	pool       *pgxpool.Pool
	repo       *repository.Repo
	encKey     []byte
	geocoder   geocoding.Geocoder
	fleet      tesla.FleetConfig
	collectors map[int64]*Collector // keyed by car_id
	vinIndex   map[string]int64     // VIN -> car_id for telemetry routing
	mu         sync.RWMutex
	log        *slog.Logger
}

func NewManager(pool *pgxpool.Pool, encKey []byte, geocoder geocoding.Geocoder, log *slog.Logger, fleet tesla.FleetConfig) *Manager {
	return &Manager{
		pool:       pool,
		repo:       repository.New(pool),
		encKey:     encKey,
		geocoder:   geocoder,
		fleet:      fleet,
		collectors: make(map[int64]*Collector),
		vinIndex:   make(map[string]int64),
		log:        log,
	}
}

// Start loads all enabled cars and begins collection.
func (m *Manager) Start(ctx context.Context) error {
	cars, err := m.repo.GetEnabledCarsWithCredentials(ctx)
	if err != nil {
		return fmt.Errorf("load cars: %w", err)
	}

	m.log.Info("loaded cars for collection", "count", len(cars))
	for _, cwc := range cars {
		m.startCollector(ctx, cwc)
	}

	go m.listenCommands(ctx)

	// Schedule token refresh checks
	go m.tokenRefreshLoop(ctx)

	return nil
}

func (m *Manager) Stop() {
	m.mu.Lock()
	defer m.mu.Unlock()
	for id, c := range m.collectors {
		c.Stop()
		delete(m.collectors, id)
	}
	clear(m.vinIndex)
}

func (m *Manager) startCollector(ctx context.Context, cwc repository.CarWithCredentials) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if _, exists := m.collectors[cwc.Car.ID]; exists {
		return
	}

	accessToken, err := crypto.Decrypt(m.encKey, cwc.Credential.AccessTokenEnc)
	if err != nil {
		m.log.Error("decrypt access token failed", "car_id", cwc.Car.ID, "error", err)
		return
	}
	refreshToken, err := crypto.Decrypt(m.encKey, cwc.Credential.RefreshTokenEnc)
	if err != nil {
		m.log.Error("decrypt refresh token failed", "car_id", cwc.Car.ID, "error", err)
		return
	}

	api, err := tesla.NewAPI(cwc.Car.APIType, cwc.Credential.Region, string(accessToken), m.fleet)
	if err != nil {
		m.log.Error("create tesla api failed", "car_id", cwc.Car.ID, "api_type", cwc.Car.APIType, "region", cwc.Credential.Region, "error", err)
		return
	}

	settings := cwc.Settings
	if tesla.DefaultAPIType(cwc.Car.APIType) == tesla.APITypeFleet {
		settings.UseStreamingAPI = false
	}

	vid := tesla.VehicleID{ID: cwc.Car.EID, DeviceID: cwc.Car.VID, VIN: cwc.Car.VIN}
	c := NewCollector(
		cwc.Car.ID, vid,
		api, m.repo, settings,
		m.encKey, cwc.Credential.ID,
		string(refreshToken),
		cwc.Credential.Region,
		m.geocoder,
		m.log,
	)
	m.collectors[cwc.Car.ID] = c
	if vin := strings.TrimSpace(cwc.Car.VIN); vin != "" {
		m.vinIndex[vin] = cwc.Car.ID
	}

	go c.Run(ctx)
	m.log.Info("started collector", "car_id", cwc.Car.ID, "vid", vid,
		"fleet_telemetry", settings.UseFleetTelemetry)
}

func (m *Manager) stopCollector(carID int64) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if c, ok := m.collectors[carID]; ok {
		c.Stop()
		// Remove VIN index entry
		for vin, id := range m.vinIndex {
			if id == carID {
				delete(m.vinIndex, vin)
				break
			}
		}
		delete(m.collectors, carID)
		m.log.Info("stopped collector", "car_id", carID)
	}
}

// listenCommands listens for pg_notify('collector_cmd') from the API process.
func (m *Manager) listenCommands(ctx context.Context) {
	for {
		if err := m.doListen(ctx); err != nil {
			if ctx.Err() != nil {
				return
			}
			m.log.Error("listen failed, reconnecting", "error", err)
			time.Sleep(5 * time.Second)
		}
	}
}

func (m *Manager) doListen(ctx context.Context) error {
	conn, err := m.pool.Acquire(ctx)
	if err != nil {
		return err
	}
	defer conn.Release()

	if _, err := conn.Exec(ctx, "LISTEN collector_cmd"); err != nil {
		return err
	}

	m.log.Info("listening on collector_cmd channel")

	for {
		notification, err := conn.Conn().WaitForNotification(ctx)
		if err != nil {
			return err
		}

		var cmd struct {
			Action string `json:"action"`
			CarID  int64  `json:"car_id"`
		}
		if err := json.Unmarshal([]byte(notification.Payload), &cmd); err != nil {
			m.log.Error("invalid command payload", "payload", notification.Payload)
			continue
		}

		m.log.Info("received command", "action", cmd.Action, "car_id", cmd.CarID)

		switch cmd.Action {
		case "start":
			cwc, err := m.loadCar(ctx, cmd.CarID)
			if err != nil {
				m.log.Error("load car for start failed", "car_id", cmd.CarID, "error", err)
				continue
			}
			m.startCollector(ctx, *cwc)
		case "stop":
			m.stopCollector(cmd.CarID)
		case "restart":
			m.stopCollector(cmd.CarID)
			cwc, err := m.loadCar(ctx, cmd.CarID)
			if err != nil {
				m.log.Error("load car for restart failed", "car_id", cmd.CarID, "error", err)
				continue
			}
			m.startCollector(ctx, *cwc)
		}
	}
}

func (m *Manager) loadCar(ctx context.Context, carID int64) (*repository.CarWithCredentials, error) {
	cars, err := m.repo.GetEnabledCarsWithCredentials(ctx)
	if err != nil {
		return nil, err
	}
	for _, cwc := range cars {
		if cwc.Car.ID == carID {
			return &cwc, nil
		}
	}
	return nil, fmt.Errorf("car %d not found or not enabled", carID)
}

// TelemetryEventHandler returns an EventHandler that routes Fleet Telemetry
// events to the appropriate collector by VIN. This is passed to the telemetry
// WebSocket server.
func (m *Manager) TelemetryEventHandler() telemetry.EventHandler {
	return func(ctx context.Context, event telemetry.Event) error {
		vin := strings.TrimSpace(event.VIN)
		if vin == "" {
			return fmt.Errorf("telemetry event missing VIN")
		}

		m.mu.RLock()
		carID, ok := m.vinIndex[vin]
		var c *Collector
		if ok {
			c = m.collectors[carID]
		}
		m.mu.RUnlock()

		if c == nil {
			m.log.Warn("telemetry event for unknown VIN (not in vinIndex)", "vin", vin)
			return telemetry.ErrSkipEvent
		}
		if c.telemetryCh == nil {
			m.log.Warn("telemetry event for non-telemetry car", "vin", vin, "car_id", carID)
			return telemetry.ErrSkipEvent
		}

		te := TelemetryEvent{
			Timestamp:   event.Timestamp,
			VehicleData: event.VehicleData,
		}
		select {
		case c.telemetryCh <- te:
		default:
			m.log.Warn("telemetry channel full, dropping event", "vin", vin, "car_id", carID)
		}
		return nil
	}
}

func (m *Manager) tokenRefreshLoop(ctx context.Context) {
	ticker := time.NewTicker(5 * time.Minute)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		// Collectors handle their own token refresh on 401.
		// This loop is a safety net: if a token is about to expire,
		// proactively refresh it.
		// For now, this is a no-op placeholder — the 401 handling is sufficient.
	}
}
