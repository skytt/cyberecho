ALTER TABLE positions ADD COLUMN IF NOT EXISTS usable_battery_level SMALLINT;
ALTER TABLE charges   ADD COLUMN IF NOT EXISTS usable_battery_level SMALLINT;
