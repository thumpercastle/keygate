-- Seat sign-in by email (20261017) and per-seat plans, member keys and
-- the email registry (20261025-20261028) were built side by side; this
-- settles where they overlap.

-- Email bodies saved under the sign-in feature's template keys move to
-- the keys the email registry reads. A body already saved under the new
-- key wins, and the old row is dropped either way.
INSERT INTO settings (key, value)
SELECT m.new_key, s.value
FROM settings s
JOIN (VALUES
    ('email_template_otp_code', 'email_template_login_code'),
    ('email_template_payment_overdue', 'email_template_dunning_second'),
    ('email_template_payment_final_notice', 'email_template_dunning_final')
) AS m(old_key, new_key) ON s.key = m.old_key
ON CONFLICT (key) DO NOTHING;
DELETE FROM settings WHERE key IN
    ('email_template_otp_code', 'email_template_payment_overdue', 'email_template_payment_final_notice');

-- A device signed in by email belongs to its seat already: a member's
-- key must never take it over as one made with the licence's key.
UPDATE activations SET predates_member_keys = false
WHERE seat_email IS NOT NULL AND predates_member_keys;

-- The sign-in feature named its (license_id, seat_email) index
-- idx_activations_seat first, so member keys' index of that name was
-- never made. Make it under its own name.
CREATE INDEX IF NOT EXISTS idx_activations_seat_id ON activations (seat_id) WHERE seat_id IS NOT NULL;

-- 20261013 added max_quantity with a default of 1 before 20261027 could
-- add it with 100; take the registry's default.
ALTER TABLE plans ALTER COLUMN max_quantity SET DEFAULT 100;

-- The same checks were added twice under two names; keep 20261027's.
ALTER TABLE plans DROP CONSTRAINT IF EXISTS plans_quantity_bounds;
ALTER TABLE plans DROP CONSTRAINT IF EXISTS plans_per_seat_subscription;
ALTER TABLE licenses DROP CONSTRAINT IF EXISTS licenses_quantity_positive;
