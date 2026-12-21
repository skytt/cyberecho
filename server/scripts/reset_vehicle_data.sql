-- Reset all vehicle telemetry/collection data while preserving user accounts,
-- car bindings, credentials, and settings.
--
-- Usage:  psql $DATABASE_URL -f scripts/reset_vehicle_data.sql

BEGIN;
TRUNCATE charges, charging_processes, positions, drives, states, updates, addresses
    RESTART IDENTITY CASCADE;
COMMIT;
