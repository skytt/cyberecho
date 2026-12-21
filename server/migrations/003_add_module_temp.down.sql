ALTER TABLE charges DROP COLUMN IF EXISTS module_temp_min;
ALTER TABLE charges DROP COLUMN IF EXISTS module_temp_max;

ALTER TABLE positions DROP COLUMN IF EXISTS module_temp_min;
ALTER TABLE positions DROP COLUMN IF EXISTS module_temp_max;
