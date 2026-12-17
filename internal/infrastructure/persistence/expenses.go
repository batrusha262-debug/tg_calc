package persistence

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/batrusha262-debug/tg_calc/internal/domain/entity"
	"github.com/jackc/pgx/v5"
)

var (
	ErrRateLimited  = errors.New("device rate limit reached")
	ErrUnauthorized = errors.New("invalid device")
	ErrConflict     = errors.New("request id already used with different details")
	ErrCategory     = errors.New("unknown category")
)

func (s *Store) Record(ctx context.Context, token string, users [2]int64, e entity.Entry) (entity.Entry, error) {
	const auth string = `
		SELECT owner_id FROM family.devices
		WHERE token_hash = $1 AND confirmed_at IS NOT NULL AND revoked_at IS NULL
		AND owner_id IN ($2, $3) FOR SHARE
	`
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return e, fmt.Errorf("begin purchase: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	err = tx.QueryRow(ctx, auth, digest(token), users[0], users[1]).Scan(&e.User)
	if errors.Is(err, pgx.ErrNoRows) {
		return e, ErrUnauthorized
	}
	if err != nil {
		return e, fmt.Errorf("identify device: %w", err)
	}
	return saveEntry(ctx, tx, e)
}

// RecordTelegram requires a user authenticated by the signed Mini App launch.
// The device endpoint always resolves its owner under a row lock in Record.
func (s *Store) RecordTelegram(ctx context.Context, user int64, e entity.Entry) (entity.Entry, error) {
	if user <= 0 {
		return e, ErrUnauthorized
	}
	e.User = user
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return e, fmt.Errorf("begin Telegram entry: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	return saveEntry(ctx, tx, e)
}

func saveEntry(ctx context.Context, tx pgx.Tx, e entity.Entry) (entity.Entry, error) {
	const query string = `
		INSERT INTO family.expenses (owner_id, request_id, category, amount, occurred_at, comment)
		SELECT $1, $2, code, $4, COALESCE($5::timestamptz, now()), $6
		FROM family.categories WHERE code = $3
		ON CONFLICT (owner_id, request_id) DO NOTHING
	`
	const lookup string = `
		SELECT id, category, amount, occurred_at, canceled_at IS NOT NULL, created_at, comment, title
		FROM family.expenses
		JOIN family.categories ON categories.code = $3
		WHERE owner_id = $1 AND request_id = $2
	`
	ok, err := allow(ctx, tx, fmt.Sprintf("entries-%d", e.User), 120)
	if err != nil {
		return e, err
	}
	if !ok {
		return e, ErrRateLimited
	}
	// Legacy Shortcuts sent empty dates. PostgreSQL now() is also the created_at
	// default, so retries can compare against the original transaction time.
	var occurredAt *time.Time
	if !e.At.IsZero() {
		occurredAt = &e.At
	}
	if _, err = tx.Exec(ctx, query, e.User, e.RequestID, e.Category, e.Amount, occurredAt, e.Comment); err != nil {
		return e, fmt.Errorf("insert purchase: %w", err)
	}
	// A separate READ COMMITTED statement sees a concurrent insert after ON CONFLICT waited.
	var existing entity.Entry
	var createdAt time.Time
	// Validate the submitted code even when a previous request won the insert.
	err = tx.QueryRow(ctx, lookup, e.User, e.RequestID, e.Category).Scan(
		&e.ID, &existing.Category, &existing.Amount, &existing.At, &e.Canceled, &createdAt, &existing.Comment, &e.CategoryTitle,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return e, ErrCategory
	}
	if err != nil {
		return e, fmt.Errorf("read saved purchase: %w", err)
	}
	if e.At.IsZero() {
		e.At = createdAt
	}
	if existing.Category != e.Category || existing.Amount != e.Amount || existing.Comment != e.Comment ||
		!existing.At.Equal(e.At.Truncate(time.Microsecond)) {
		return e, ErrConflict
	}
	if err = tx.Commit(ctx); err != nil {
		return e, fmt.Errorf("commit purchase: %w", err)
	}
	return e, nil
}

func (s *Store) Cancel(ctx context.Context, user, id int64) (bool, error) {
	const query string = `
		UPDATE family.expenses SET canceled_at = now()
		WHERE id = $1 AND owner_id = $2 AND canceled_at IS NULL
	`
	tag, err := s.pool.Exec(ctx, query, id, user)
	if err != nil {
		return false, fmt.Errorf("cancel purchase: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

func (s *Store) Latest(ctx context.Context, user int64) ([]entity.Entry, error) {
	const query string = `
		SELECT id, owner_id, category, amount, occurred_at, comment, title FROM family.expenses
		JOIN family.categories ON categories.code = expenses.category
		WHERE owner_id = $1 AND canceled_at IS NULL
		ORDER BY created_at DESC, id DESC LIMIT 5
	`
	return s.read(ctx, query, user)
}

func (s *Store) Range(ctx context.Context, users [2]int64, from, to time.Time) ([]entity.Entry, error) {
	const query string = `
		SELECT id, owner_id, category, amount, occurred_at, comment, title FROM family.expenses
		JOIN family.categories ON categories.code = expenses.category
		WHERE owner_id IN ($1, $2) AND canceled_at IS NULL
		AND occurred_at >= $3 AND occurred_at < $4
		ORDER BY occurred_at, id
	`
	return s.read(ctx, query, users[0], users[1], from, to)
}

func (s *Store) read(ctx context.Context, query string, args ...any) ([]entity.Entry, error) {
	rows, err := s.pool.Query(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("query purchases: %w", err)
	}
	defer rows.Close()
	var items []entity.Entry
	for rows.Next() {
		var e entity.Entry
		if err := rows.Scan(&e.ID, &e.User, &e.Category, &e.Amount, &e.At, &e.Comment, &e.CategoryTitle); err != nil {
			return nil, fmt.Errorf("scan purchase: %w", err)
		}
		items = append(items, e)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("read purchases: %w", err)
	}
	return items, nil
}
