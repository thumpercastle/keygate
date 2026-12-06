-- The email bodies stay under the registry's keys, and the devices stay
-- seat-bound: there is no telling which rows the up moved.
DROP INDEX IF EXISTS idx_activations_seat_id;
ALTER TABLE plans ALTER COLUMN max_quantity SET DEFAULT 1;
