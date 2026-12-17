package persistence

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

func (s *Store) Pair(ctx context.Context, token, ticket, code string) error {
	const query string = `
		WITH expired AS (
			DELETE FROM family.devices
			WHERE expires_at <= now() AND (confirmed_at IS NULL OR revoked_at IS NOT NULL)
		)
		INSERT INTO family.devices (token_hash, ticket_hash, code, expires_at)
		VALUES ($1, $2, $3, now() + interval '5 minutes')
	`
	if _, err := s.pool.Exec(ctx, query, digest(token), digest(ticket), code); err != nil {
		return fmt.Errorf("create pairing: %w", err)
	}
	return nil
}

func (s *Store) Claim(ctx context.Context, ticket string, user int64) (string, error) {
	const query string = `
		UPDATE family.devices SET owner_id = $2
		WHERE ticket_hash = $1 AND confirmed_at IS NULL AND expires_at > now()
		AND (owner_id IS NULL OR owner_id = $2)
		RETURNING code
	`
	var code string
	err := s.pool.QueryRow(ctx, query, digest(ticket), user).Scan(&code)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("claim pairing: %w", err)
	}
	return code, nil
}

func (s *Store) Confirm(ctx context.Context, ticket string, user int64) (bool, error) {
	const lock string = `SELECT pg_advisory_xact_lock($1::bigint)`
	// A link opened late must not replace a more recently issued pairing.
	// The common five-minute lifetime makes expires_at an ordering key.
	const query string = `
        UPDATE family.devices AS candidate SET confirmed_at = now()
        WHERE ticket_hash = $1 AND owner_id = $2 AND confirmed_at IS NULL
          AND expires_at > clock_timestamp()
          AND NOT EXISTS (
              SELECT 1 FROM family.devices AS newer
              WHERE newer.owner_id = $2 AND newer.confirmed_at IS NOT NULL
                AND newer.expires_at >= candidate.expires_at
          )
    `
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return false, fmt.Errorf("begin device activation: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err = tx.Exec(ctx, lock, user); err != nil {
		return false, fmt.Errorf("lock device owner: %w", err)
	}
	if _, err = tx.Exec(ctx, revokeQuery, user); err != nil {
		return false, fmt.Errorf("replace device: %w", err)
	}
	result, err := tx.Exec(ctx, query, digest(ticket), user)
	if err != nil {
		return false, fmt.Errorf("activate device: %w", err)
	}
	// Roll back revocation too if the ticket was used, expired or belongs to someone else.
	if result.RowsAffected() == 0 {
		return false, nil
	}
	if err = tx.Commit(ctx); err != nil {
		return false, fmt.Errorf("commit activation: %w", err)
	}
	return true, nil
}

const revokeQuery string = `
 UPDATE family.devices SET revoked_at = now()
 WHERE owner_id = $1 AND confirmed_at IS NOT NULL AND revoked_at IS NULL`

// Tie the confirmation to the active pairing, never to a future phone.
func (s *Store) DeviceVersion(ctx context.Context, user int64) (string, error) {
	const query string = `
        SELECT left(encode(ticket_hash, 'hex'), 24) FROM family.devices
        WHERE owner_id = $1 AND confirmed_at IS NOT NULL AND revoked_at IS NULL
    `
	var version string
	err := s.pool.QueryRow(ctx, query, user).Scan(&version)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("find active device: %w", err)
	}
	return version, nil
}

func (s *Store) Revoke(ctx context.Context, user int64, version string) (bool, error) {
	const query string = revokeQuery + ` AND left(encode(ticket_hash,'hex'),24) = $2`
	result, err := s.pool.Exec(ctx, query, user, version)
	if err != nil {
		return false, fmt.Errorf("revoke device: %w", err)
	}
	return result.RowsAffected() == 1, nil
}
