-- +goose Up
SET LOCAL lock_timeout = '3s';
CREATE TABLE family.categories (
    code TEXT PRIMARY KEY,
    title TEXT NOT NULL
);
COMMENT ON COLUMN family.categories.code IS 'Stable device code; income codes start with in_';
COMMENT ON COLUMN family.categories.title IS 'Family-visible category name';
ALTER TABLE family.categories
    ADD CONSTRAINT category_code_length CHECK (char_length(code) BETWEEN 1 AND 48),
    ADD CONSTRAINT category_title_length CHECK (char_length(title) BETWEEN 1 AND 32);
CREATE UNIQUE INDEX category_title_per_kind
    ON family.categories ((left(code, 3) = 'in_'), lower(title COLLATE pg_c_utf8));
INSERT INTO family.categories (code, title) VALUES
    ('food','Продукты'), ('cafe','Кафе'), ('transport','Транспорт'),
    ('home','Дом'), ('health','Здоровье'), ('fun','Досуг'), ('other','Другое'),
    ('in_salary','Зарплата'), ('in_bonus','Премия'), ('in_work','Подработка'),
    ('in_gift','Подарок'), ('in_other','Прочие доходы');

ALTER TABLE family.expenses
    ADD COLUMN comment TEXT NOT NULL DEFAULT '',
    ADD CONSTRAINT expense_comment_length CHECK (char_length(comment) <= 200),
    DROP CONSTRAINT valid_category,
    ADD CONSTRAINT expense_category_fk FOREIGN KEY (category) REFERENCES family.categories(code);
COMMENT ON COLUMN family.expenses.comment IS 'Optional note visible to both family members';

-- +goose Down
SET LOCAL lock_timeout = '3s';
LOCK TABLE family.expenses, family.categories IN ACCESS EXCLUSIVE MODE;
-- +goose StatementBegin
DO $$
BEGIN
    IF EXISTS (SELECT FROM family.expenses WHERE comment <> '')
        OR EXISTS (SELECT FROM family.categories WHERE code NOT IN (
            'food','cafe','transport','home','health','fun','other',
            'in_salary','in_bonus','in_work','in_gift','in_other'
        )) THEN
        RAISE EXCEPTION 'Rollback would discard custom categories or comments';
    END IF;
END $$;
-- +goose StatementEnd
ALTER TABLE family.expenses
    DROP CONSTRAINT expense_category_fk,
    DROP COLUMN comment,
    ADD CONSTRAINT valid_category CHECK (category IN (
        'food','cafe','transport','home','health','fun','other',
        'in_salary','in_bonus','in_work','in_gift','in_other'
    ));
DROP TABLE family.categories;
