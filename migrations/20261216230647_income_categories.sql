-- +goose Up
SET LOCAL lock_timeout = '3s';
ALTER TABLE family.expenses
    DROP CONSTRAINT valid_category,
    ADD CONSTRAINT valid_category CHECK (category IN (
        'food','cafe','transport','home','health','fun','other',
        'in_salary','in_bonus','in_work','in_gift','in_other'
    ));

-- +goose Down
-- Refuse rollback if income exists, never delete or reclassify a user's entry.
SET LOCAL lock_timeout = '3s';
ALTER TABLE family.expenses
    DROP CONSTRAINT valid_category,
    ADD CONSTRAINT valid_category CHECK (category IN ('food','cafe','transport','home','health','fun','other'));
