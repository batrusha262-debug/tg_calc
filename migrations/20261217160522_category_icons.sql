-- +goose Up
SET LOCAL lock_timeout = '3s';
ALTER TABLE family.categories
    ADD COLUMN icon TEXT NOT NULL DEFAULT '',
    ADD CONSTRAINT category_icon_length CHECK (char_length(icon) <= 32);
COMMENT ON COLUMN family.categories.icon IS 'Preset icon code; empty keeps the original category appearance';

-- +goose Down
SET LOCAL lock_timeout = '3s';
LOCK TABLE family.categories IN ACCESS EXCLUSIVE MODE;
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT FROM family.categories WHERE icon <> '') THEN
        RAISE EXCEPTION 'Rollback would discard selected category icons';
    END IF;
END $$;
-- +goose StatementEnd
ALTER TABLE family.categories DROP COLUMN icon;
