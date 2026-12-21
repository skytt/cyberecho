-- Core schema derived from TeslaMate's data model.
-- Tables, columns, and relationships match TeslaMate's PostgreSQL schema for compatibility.
-- Consolidated from historical migrations into a single baseline.

CREATE EXTENSION IF NOT EXISTS cube;
CREATE EXTENSION IF NOT EXISTS earthdistance;

-- ─── Core Tables ────

-- Car settings (referenced by cars)
CREATE TABLE car_settings (
    id                      SERIAL PRIMARY KEY,
    suspend_min             INTEGER NOT NULL DEFAULT 21,
    suspend_after_idle_min  INTEGER NOT NULL DEFAULT 15,
    req_not_unlocked        BOOLEAN NOT NULL DEFAULT false,
    free_supercharging      BOOLEAN NOT NULL DEFAULT false,
    use_streaming_api       BOOLEAN NOT NULL DEFAULT true,
    enabled                 BOOLEAN NOT NULL DEFAULT true,
    lfp_battery             BOOLEAN NOT NULL DEFAULT false,
    use_fleet_telemetry     BOOLEAN NOT NULL DEFAULT false,
    default_cost_per_kwh    DOUBLE PRECISION DEFAULT 0.6
);

-- Cars
CREATE TABLE cars (
    id              SERIAL PRIMARY KEY,
    eid             BIGINT UNIQUE NOT NULL,
    vid             BIGINT UNIQUE NOT NULL,
    vin             VARCHAR(17) NOT NULL DEFAULT '',
    name            VARCHAR(255) NOT NULL DEFAULT '',
    model           VARCHAR(2) NOT NULL DEFAULT '',
    trim_badging    VARCHAR(16) NOT NULL DEFAULT '',
    marketing_name  VARCHAR(64) NOT NULL DEFAULT '',
    exterior_color  VARCHAR(64) NOT NULL DEFAULT '',
    wheel_type      VARCHAR(64) NOT NULL DEFAULT '',
    spoiler_type    VARCHAR(64) NOT NULL DEFAULT '',
    efficiency      DOUBLE PRECISION NOT NULL DEFAULT 0,
    settings_id     INTEGER REFERENCES car_settings(id),
    api_type        VARCHAR(8) NOT NULL DEFAULT 'owner'
);

-- Addresses (geocoded locations)
CREATE TABLE addresses (
    id              SERIAL PRIMARY KEY,
    display_name    TEXT,
    latitude        DOUBLE PRECISION NOT NULL,
    longitude       DOUBLE PRECISION NOT NULL,
    name            VARCHAR(512),
    house_number    VARCHAR(64),
    road            VARCHAR(512),
    neighbourhood   VARCHAR(512),
    city            VARCHAR(512),
    county          VARCHAR(512),
    postcode        VARCHAR(64),
    state           VARCHAR(512),
    state_district  VARCHAR(512),
    country         VARCHAR(512),
    raw             JSONB,
    osm_id          BIGINT,
    osm_type        VARCHAR(16),
    geofence_id     INTEGER
);

-- Geofences
CREATE TABLE geofences (
    id              SERIAL PRIMARY KEY,
    name            VARCHAR(255) NOT NULL,
    latitude        DOUBLE PRECISION NOT NULL,
    longitude       DOUBLE PRECISION NOT NULL,
    radius          INTEGER NOT NULL DEFAULT 50,
    billing_type    VARCHAR(16),
    cost_per_unit   DOUBLE PRECISION,
    session_fee     DOUBLE PRECISION
);

ALTER TABLE addresses ADD CONSTRAINT addresses_geofence_id_fkey
    FOREIGN KEY (geofence_id) REFERENCES geofences(id) ON DELETE SET NULL;

-- Online/offline/asleep state periods
CREATE TABLE states (
    id          BIGSERIAL PRIMARY KEY,
    car_id      INTEGER NOT NULL REFERENCES cars(id),
    state       VARCHAR(16) NOT NULL,
    start_date  TIMESTAMPTZ NOT NULL,
    end_date    TIMESTAMPTZ
);

-- Drives (trip summary)
CREATE TABLE drives (
    id                  BIGSERIAL PRIMARY KEY,
    car_id              INTEGER NOT NULL REFERENCES cars(id),
    start_date          TIMESTAMPTZ NOT NULL,
    end_date            TIMESTAMPTZ,
    start_position_id   BIGINT,
    end_position_id     BIGINT,
    start_address_id    INTEGER REFERENCES addresses(id),
    end_address_id      INTEGER REFERENCES addresses(id),
    start_geofence_id   INTEGER REFERENCES geofences(id),
    end_geofence_id     INTEGER REFERENCES geofences(id),
    outside_temp_avg    DOUBLE PRECISION,
    inside_temp_avg     DOUBLE PRECISION,
    speed_max           SMALLINT,
    power_max           SMALLINT,
    power_min           SMALLINT,
    start_ideal_range_km    DOUBLE PRECISION,
    end_ideal_range_km      DOUBLE PRECISION,
    start_rated_range_km    DOUBLE PRECISION,
    end_rated_range_km      DOUBLE PRECISION,
    start_km            DOUBLE PRECISION,
    end_km              DOUBLE PRECISION,
    distance            DOUBLE PRECISION,
    duration_min         INTEGER,
    ascent              INTEGER,
    descent             INTEGER
);

-- Positions (GPS + vehicle snapshot, the biggest table)
CREATE TABLE positions (
    id                      BIGSERIAL PRIMARY KEY,
    car_id                  INTEGER NOT NULL REFERENCES cars(id),
    drive_id                BIGINT REFERENCES drives(id),
    date                    TIMESTAMPTZ NOT NULL,
    latitude                DOUBLE PRECISION NOT NULL,
    longitude               DOUBLE PRECISION NOT NULL,
    speed                   SMALLINT,
    power                   SMALLINT,
    odometer                DOUBLE PRECISION,
    ideal_battery_range_km  DOUBLE PRECISION,
    est_battery_range_km    DOUBLE PRECISION,
    rated_battery_range_km  DOUBLE PRECISION,
    battery_level           SMALLINT,
    usable_battery_level    SMALLINT,
    outside_temp            DOUBLE PRECISION,
    inside_temp             DOUBLE PRECISION,
    is_front_defroster_on   BOOLEAN,
    is_rear_defroster_on    BOOLEAN,
    is_climate_on           BOOLEAN,
    fan_status              SMALLINT,
    driver_temp_setting     DOUBLE PRECISION,
    passenger_temp_setting  DOUBLE PRECISION,
    battery_heater          BOOLEAN,
    battery_heater_on       BOOLEAN,
    battery_heater_no_power BOOLEAN,
    tpms_pressure_fl        DOUBLE PRECISION,
    tpms_pressure_fr        DOUBLE PRECISION,
    tpms_pressure_rl        DOUBLE PRECISION,
    tpms_pressure_rr        DOUBLE PRECISION
);

ALTER TABLE drives ADD CONSTRAINT drives_start_position_id_fkey
    FOREIGN KEY (start_position_id) REFERENCES positions(id);
ALTER TABLE drives ADD CONSTRAINT drives_end_position_id_fkey
    FOREIGN KEY (end_position_id) REFERENCES positions(id);

-- Charging processes (session summary)
CREATE TABLE charging_processes (
    id                  BIGSERIAL PRIMARY KEY,
    car_id              INTEGER NOT NULL REFERENCES cars(id),
    position_id         BIGINT REFERENCES positions(id),
    address_id          INTEGER REFERENCES addresses(id),
    geofence_id         INTEGER REFERENCES geofences(id),
    start_date          TIMESTAMPTZ NOT NULL,
    end_date            TIMESTAMPTZ,
    charge_energy_added DOUBLE PRECISION,
    charge_energy_used  DOUBLE PRECISION,
    start_battery_level SMALLINT,
    end_battery_level   SMALLINT,
    start_ideal_range_km    DOUBLE PRECISION,
    end_ideal_range_km      DOUBLE PRECISION,
    start_rated_range_km    DOUBLE PRECISION,
    end_rated_range_km      DOUBLE PRECISION,
    duration_min        INTEGER,
    outside_temp_avg    DOUBLE PRECISION,
    cost                DOUBLE PRECISION
);

-- Individual charge snapshots
CREATE TABLE charges (
    id                      BIGSERIAL PRIMARY KEY,
    charging_process_id     BIGINT NOT NULL REFERENCES charging_processes(id),
    date                    TIMESTAMPTZ NOT NULL,
    battery_level           SMALLINT,
    usable_battery_level    SMALLINT,
    charge_energy_added     DOUBLE PRECISION,
    charger_power           INTEGER,
    charger_actual_current  INTEGER,
    charger_phases          SMALLINT,
    charger_pilot_current   INTEGER,
    charger_voltage         INTEGER,
    conn_charge_cable       VARCHAR(64),
    fast_charger_present    BOOLEAN,
    fast_charger_brand      VARCHAR(64),
    fast_charger_type       VARCHAR(64),
    ideal_battery_range_km  DOUBLE PRECISION,
    rated_battery_range_km  DOUBLE PRECISION,
    outside_temp            DOUBLE PRECISION,
    battery_heater_on       BOOLEAN,
    battery_heater          BOOLEAN,
    battery_heater_no_power BOOLEAN,
    not_enough_power_to_heat BOOLEAN,
    ac_charging_energy_in   DOUBLE PRECISION
);

-- Software updates
CREATE TABLE updates (
    id          BIGSERIAL PRIMARY KEY,
    car_id      INTEGER NOT NULL REFERENCES cars(id),
    start_date  TIMESTAMPTZ NOT NULL,
    end_date    TIMESTAMPTZ,
    version     VARCHAR(64)
);

-- ─── SaaS Tables ────

CREATE TABLE users (
    id              BIGSERIAL PRIMARY KEY,
    wechat_openid   VARCHAR(64) UNIQUE NOT NULL,
    wechat_unionid  VARCHAR(64),
    nickname        VARCHAR(128) NOT NULL DEFAULT '',
    avatar_url      TEXT NOT NULL DEFAULT '',
    phone           VARCHAR(20),
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE user_cars (
    user_id     BIGINT NOT NULL REFERENCES users(id),
    car_id      INTEGER NOT NULL REFERENCES cars(id),
    is_active   BOOLEAN NOT NULL DEFAULT false,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    PRIMARY KEY (user_id, car_id)
);

CREATE TABLE tesla_credentials (
    id                  BIGSERIAL PRIMARY KEY,
    user_id             BIGINT NOT NULL REFERENCES users(id),
    access_token_enc    BYTEA NOT NULL,
    refresh_token_enc   BYTEA NOT NULL,
    expires_at          TIMESTAMPTZ NOT NULL,
    region              VARCHAR(8) NOT NULL DEFAULT 'cn',
    created_at          TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at          TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- ─── Tesla Fleet Bind Sessions ────

CREATE TABLE tesla_bind_sessions (
    id              BIGSERIAL PRIMARY KEY,
    session_id      VARCHAR(64) NOT NULL,
    user_id         BIGINT NOT NULL REFERENCES users(id),
    region          VARCHAR(8) NOT NULL DEFAULT 'cn',
    status          VARCHAR(24) NOT NULL,
    state           VARCHAR(128),
    code_verifier   VARCHAR(128),
    redirect_uri    TEXT,
    error_code      VARCHAR(64),
    error_message   TEXT,
    cars_count      INTEGER NOT NULL DEFAULT 0,
    expires_at      TIMESTAMPTZ NOT NULL,
    completed_at    TIMESTAMPTZ,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- ─── Indexes ────

CREATE UNIQUE INDEX cars_vin_idx ON cars (vin) WHERE vin != '';

-- Unique index on rounded coordinates for address deduplication (~11m precision).
-- Using an expression index avoids adding extra columns.
CREATE UNIQUE INDEX IF NOT EXISTS addresses_coord_dedup_idx
    ON addresses (ROUND(latitude::numeric, 4), ROUND(longitude::numeric, 4));

CREATE INDEX states_car_id_idx ON states (car_id);
CREATE INDEX states_start_date_idx ON states USING BRIN (start_date);

CREATE INDEX drives_car_id_idx ON drives (car_id);
CREATE INDEX drives_start_date_idx ON drives USING BRIN (start_date);

-- BRIN indexes for time-series data (much smaller than BTREE, per TeslaMate optimization)
CREATE INDEX positions_car_id_idx ON positions (car_id);
CREATE INDEX positions_date_idx ON positions USING BRIN (date);
CREATE INDEX positions_drive_id_idx ON positions (drive_id) WHERE drive_id IS NOT NULL;

CREATE INDEX charging_processes_car_id_idx ON charging_processes (car_id);
CREATE INDEX charging_processes_start_date_idx ON charging_processes USING BRIN (start_date);

CREATE INDEX charges_charging_process_id_idx ON charges (charging_process_id);
CREATE INDEX charges_date_idx ON charges USING BRIN (date);

CREATE INDEX updates_car_id_idx ON updates (car_id);

CREATE INDEX user_cars_car_id_idx ON user_cars (car_id);

-- Only one active car per user
CREATE UNIQUE INDEX user_cars_active_idx ON user_cars (user_id) WHERE is_active = true;

CREATE UNIQUE INDEX tesla_credentials_user_id_idx ON tesla_credentials (user_id);

CREATE UNIQUE INDEX tesla_bind_sessions_session_id_idx ON tesla_bind_sessions (session_id);
CREATE UNIQUE INDEX tesla_bind_sessions_state_idx ON tesla_bind_sessions (state) WHERE state IS NOT NULL;
CREATE INDEX tesla_bind_sessions_user_id_idx ON tesla_bind_sessions (user_id);
CREATE INDEX tesla_bind_sessions_status_idx ON tesla_bind_sessions (status);
CREATE INDEX tesla_bind_sessions_expires_at_idx ON tesla_bind_sessions (expires_at);

-- ─── NOTIFY Triggers ────
-- PG NOTIFY triggers for collector → api real-time communication.
-- Notify for collector_cmd: api → collector communication (add/remove vehicle).
-- No trigger needed; api calls pg_notify('collector_cmd', ...) directly via SQL.

CREATE OR REPLACE FUNCTION notify_vehicle_update() RETURNS trigger AS $$
BEGIN
    PERFORM pg_notify('vehicle_updates', json_build_object(
        'table', TG_TABLE_NAME,
        'car_id', NEW.car_id,
        'id', NEW.id
    )::text);
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

-- charges has no car_id; resolve via charging_processes
CREATE OR REPLACE FUNCTION notify_charge_update() RETURNS trigger AS $$
DECLARE
    v_car_id integer;
BEGIN
    SELECT car_id INTO v_car_id FROM charging_processes WHERE id = NEW.charging_process_id;
    PERFORM pg_notify('vehicle_updates', json_build_object(
        'table', TG_TABLE_NAME,
        'car_id', v_car_id,
        'id', NEW.id
    )::text);
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

CREATE TRIGGER positions_notify
    AFTER INSERT ON positions
    FOR EACH ROW EXECUTE FUNCTION notify_vehicle_update();

CREATE TRIGGER states_notify
    AFTER INSERT OR UPDATE ON states
    FOR EACH ROW EXECUTE FUNCTION notify_vehicle_update();

CREATE TRIGGER charges_notify
    AFTER INSERT ON charges
    FOR EACH ROW
    EXECUTE FUNCTION notify_charge_update();
