package repository

import (
	"context"
	"fmt"

	"github.com/skytt/cyberecho/server/internal/model"
	"github.com/skytt/cyberecho/server/internal/tesla"
)

// NotifyCollector sends a command to the collector process via pg_notify.
func (r *Repo) NotifyCollector(ctx context.Context, action string, carID int64) error {
	payload := fmt.Sprintf(`{"action":%q,"car_id":%d}`, action, carID)
	_, err := r.db.Exec(ctx, "SELECT pg_notify('collector_cmd', $1)", payload)
	return err
}

func (r *Repo) UpsertCar(ctx context.Context, car *model.Car) (*model.Car, error) {
	var c model.Car
	apiType := tesla.NormalizeAPIType(car.APIType)
	if !tesla.IsKnownAPIType(apiType) {
		apiType = ""
	}

	err := r.db.QueryRow(ctx, `
		WITH ensure_settings AS (
			INSERT INTO car_settings (suspend_min, suspend_after_idle_min, req_not_unlocked,
				free_supercharging, use_streaming_api, use_fleet_telemetry, enabled, default_cost_per_kwh)
			SELECT 21, 15, false, false, false, false, true, 0.6
			WHERE NOT EXISTS (SELECT 1 FROM cars WHERE eid = $1)
			RETURNING id
		)

		INSERT INTO cars (eid, vid, vin, name, model, trim_badging, exterior_color, wheel_type, spoiler_type, efficiency, api_type, settings_id)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, COALESCE(NULLIF($11, ''), 'owner'), (SELECT id FROM ensure_settings))
		ON CONFLICT (eid) DO UPDATE SET
			name = COALESCE(NULLIF(EXCLUDED.name, ''), cars.name),
			model = COALESCE(NULLIF(EXCLUDED.model, ''), cars.model),
			trim_badging = COALESCE(NULLIF(EXCLUDED.trim_badging, ''), cars.trim_badging),
			exterior_color = COALESCE(NULLIF(EXCLUDED.exterior_color, ''), cars.exterior_color),
			wheel_type = COALESCE(NULLIF(EXCLUDED.wheel_type, ''), cars.wheel_type),
			spoiler_type = COALESCE(NULLIF(EXCLUDED.spoiler_type, ''), cars.spoiler_type),
			efficiency = CASE WHEN EXCLUDED.efficiency > 0 THEN EXCLUDED.efficiency ELSE cars.efficiency END,
			api_type = CASE WHEN $11 = '' THEN cars.api_type ELSE EXCLUDED.api_type END
		RETURNING id, eid, vid, vin, name, model, trim_badging, marketing_name,
		          exterior_color, wheel_type, spoiler_type, efficiency, api_type, settings_id`,
		car.EID, car.VID, car.VIN, car.Name, car.Model, car.TrimBadging,
		car.ExteriorColor, car.WheelType, car.SpoilerType, car.Efficiency, apiType,
	).Scan(&c.ID, &c.EID, &c.VID, &c.VIN, &c.Name, &c.Model, &c.TrimBadging, &c.MarketingName,
		&c.ExteriorColor, &c.WheelType, &c.SpoilerType, &c.Efficiency, &c.APIType, &c.SettingsID)
	return &c, err
}

func (r *Repo) GetCar(ctx context.Context, id int64) (*model.Car, error) {
	var c model.Car
	err := r.db.QueryRow(ctx, `
		SELECT id, eid, vid, vin, name, model, trim_badging, marketing_name,
		       exterior_color, wheel_type, spoiler_type, efficiency, api_type, settings_id
		FROM cars WHERE id = $1`, id,
	).Scan(&c.ID, &c.EID, &c.VID, &c.VIN, &c.Name, &c.Model, &c.TrimBadging, &c.MarketingName,
		&c.ExteriorColor, &c.WheelType, &c.SpoilerType, &c.Efficiency, &c.APIType, &c.SettingsID)
	return &c, err
}

func (r *Repo) GetCarByVIN(ctx context.Context, vin string) (*model.Car, error) {
	var c model.Car
	err := r.db.QueryRow(ctx, `
		SELECT id, eid, vid, vin, name, model, trim_badging, marketing_name,
		       exterior_color, wheel_type, spoiler_type, efficiency, api_type, settings_id
		FROM cars WHERE vin = $1`, vin,
	).Scan(&c.ID, &c.EID, &c.VID, &c.VIN, &c.Name, &c.Model, &c.TrimBadging, &c.MarketingName,
		&c.ExteriorColor, &c.WheelType, &c.SpoilerType, &c.Efficiency, &c.APIType, &c.SettingsID)
	return &c, err
}

func (r *Repo) GetCarSettings(ctx context.Context, carID int64) (*model.CarSettings, error) {
	var cs model.CarSettings
	err := r.db.QueryRow(ctx, `
		SELECT cs.id, cs.suspend_min, cs.suspend_after_idle_min, cs.req_not_unlocked,
		       cs.free_supercharging, cs.use_streaming_api, cs.use_fleet_telemetry, cs.enabled,
		       cs.default_cost_per_kwh
		FROM car_settings cs
		JOIN cars c ON c.settings_id = cs.id
		WHERE c.id = $1`, carID,
	).Scan(&cs.ID, &cs.SuspendMin, &cs.SuspendAfterIdleMin, &cs.ReqNotUnlocked,
		&cs.FreeSupercharging, &cs.UseStreamingAPI, &cs.UseFleetTelemetry, &cs.Enabled,
		&cs.DefaultCostPerKWh)

	return &cs, err
}

func (r *Repo) UpdateCarSettings(ctx context.Context, carID int64, cs *model.CarSettings) error {
	_, err := r.db.Exec(ctx, `
		UPDATE car_settings SET
			suspend_min = $2, suspend_after_idle_min = $3, req_not_unlocked = $4,
			free_supercharging = $5, use_streaming_api = $6, use_fleet_telemetry = $7, enabled = $8,
			default_cost_per_kwh = $9
		FROM cars WHERE cars.settings_id = car_settings.id AND cars.id = $1`,
		carID, cs.SuspendMin, cs.SuspendAfterIdleMin, cs.ReqNotUnlocked,
		cs.FreeSupercharging, cs.UseStreamingAPI, cs.UseFleetTelemetry, cs.Enabled,
		cs.DefaultCostPerKWh)
	return err
}

// CarWithCredentials carries everything the collector needs to start.
type CarWithCredentials struct {
	Car        model.Car
	Settings   model.CarSettings
	UserID     int64
	Credential model.TeslaCredential
}

func (r *Repo) GetEnabledCarsWithCredentials(ctx context.Context) ([]CarWithCredentials, error) {
	rows, err := r.db.Query(ctx, `
		SELECT DISTINCT ON (c.id)
			c.id, c.eid, c.vid, c.vin, c.name, c.model, c.efficiency, c.api_type,
			cs.id, cs.suspend_min, cs.suspend_after_idle_min, cs.req_not_unlocked,
			cs.use_streaming_api, cs.use_fleet_telemetry, cs.free_supercharging, cs.enabled,
			cs.default_cost_per_kwh,
			uc.user_id,
			tc.id, tc.access_token_enc, tc.refresh_token_enc, tc.expires_at, tc.region
		FROM cars c
		JOIN car_settings cs ON cs.id = c.settings_id
		JOIN user_cars uc ON uc.car_id = c.id
		JOIN tesla_credentials tc ON tc.user_id = uc.user_id
		WHERE cs.enabled = true
		ORDER BY c.id, tc.updated_at DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var results []CarWithCredentials
	for rows.Next() {
		var cwc CarWithCredentials
		if err := rows.Scan(
			&cwc.Car.ID, &cwc.Car.EID, &cwc.Car.VID, &cwc.Car.VIN, &cwc.Car.Name, &cwc.Car.Model, &cwc.Car.Efficiency, &cwc.Car.APIType,
			&cwc.Settings.ID, &cwc.Settings.SuspendMin, &cwc.Settings.SuspendAfterIdleMin, &cwc.Settings.ReqNotUnlocked,
			&cwc.Settings.UseStreamingAPI, &cwc.Settings.UseFleetTelemetry, &cwc.Settings.FreeSupercharging, &cwc.Settings.Enabled,
			&cwc.Settings.DefaultCostPerKWh,
			&cwc.UserID,
			&cwc.Credential.ID, &cwc.Credential.AccessTokenEnc, &cwc.Credential.RefreshTokenEnc,
			&cwc.Credential.ExpiresAt, &cwc.Credential.Region,
		); err != nil {
			return nil, err
		}
		results = append(results, cwc)
	}
	return results, rows.Err()
}
