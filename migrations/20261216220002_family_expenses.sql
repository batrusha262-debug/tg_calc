-- +goose Up
CREATE SCHEMA family;
REVOKE ALL ON SCHEMA family FROM PUBLIC;

CREATE TABLE family.devices (
 token_hash BYTEA PRIMARY KEY,
 ticket_hash BYTEA NOT NULL,
 code TEXT NOT NULL,
 expires_at TIMESTAMPTZ NOT NULL,
 owner_id BIGINT,
 confirmed_at TIMESTAMPTZ,
 revoked_at TIMESTAMPTZ
);
ALTER TABLE family.devices ADD CONSTRAINT unique_ticket UNIQUE (ticket_hash);
CREATE UNIQUE INDEX one_device_per_user ON family.devices (owner_id)
 WHERE confirmed_at IS NOT NULL AND revoked_at IS NULL;
COMMENT ON COLUMN family.devices.token_hash IS 'SHA-256 of write credential';
COMMENT ON COLUMN family.devices.ticket_hash IS 'SHA-256 of single-use Telegram start parameter';
COMMENT ON COLUMN family.devices.code IS 'Display only, never authenticates the user';
COMMENT ON COLUMN family.devices.expires_at IS 'Deadline for initial confirmation';
COMMENT ON COLUMN family.devices.owner_id IS 'Telegram user claiming this device';
COMMENT ON COLUMN family.devices.confirmed_at IS 'Time of activation';
COMMENT ON COLUMN family.devices.revoked_at IS 'Time of revocation or replacement';

CREATE TABLE family.expenses (
 id BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
 owner_id BIGINT NOT NULL,
 request_id TEXT NOT NULL,
 amount BIGINT NOT NULL,
 category TEXT NOT NULL,
 occurred_at TIMESTAMPTZ NOT NULL,
 created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
 canceled_at TIMESTAMPTZ
);
ALTER TABLE family.expenses
 ADD CONSTRAINT one_purchase UNIQUE (owner_id, request_id),
 ADD CONSTRAINT valid_request CHECK (char_length(request_id) BETWEEN 1 AND 100),
 ADD CONSTRAINT valid_amount CHECK (amount BETWEEN 1 AND 99999999999),
 ADD CONSTRAINT valid_category CHECK (category IN ('food','cafe','transport','home','health','fun','other'));
CREATE INDEX active_period ON family.expenses (occurred_at) WHERE canceled_at IS NULL;
COMMENT ON COLUMN family.expenses.id IS 'Stable purchase number for cancellation';
COMMENT ON COLUMN family.expenses.owner_id IS 'Telegram user resolved by credential';
COMMENT ON COLUMN family.expenses.request_id IS 'Client-generated purchase identifier retained on retries';
COMMENT ON COLUMN family.expenses.amount IS 'Integer kopecks';
COMMENT ON COLUMN family.expenses.category IS 'Stable Shortcut category code';
COMMENT ON COLUMN family.expenses.occurred_at IS 'Time of payment supplied by the device';
COMMENT ON COLUMN family.expenses.created_at IS 'Time of first receipt';
COMMENT ON COLUMN family.expenses.canceled_at IS 'Soft cancellation, retains idempotency key';

CREATE TABLE family.limits (
 bucket TEXT PRIMARY KEY,
 until_at TIMESTAMPTZ NOT NULL,
 hits INTEGER NOT NULL
);
COMMENT ON COLUMN family.limits.bucket IS 'Operation scope, no device secrets';
COMMENT ON COLUMN family.limits.until_at IS 'Fixed window expiry';
COMMENT ON COLUMN family.limits.hits IS 'Attempts during this window';

-- +goose Down
DROP TABLE family.limits, family.expenses, family.devices;
DROP SCHEMA family;
