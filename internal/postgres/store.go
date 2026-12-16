package postgres

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Store struct{ pool *pgxpool.Pool }

func Open(ctx context.Context, dsn string) (*Store, error) {
	cfg, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		return nil, fmt.Errorf("parse database config: %w", err)
	}
	cfg.MaxConns = 3
	cfg.MinConns = 0
	cfg.MaxConnIdleTime = time.Minute
	cfg.ConnConfig.DefaultQueryExecMode = pgx.QueryExecModeExec
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, fmt.Errorf("create database pool: %w", err)
	}
	return &Store{pool}, nil
}

func (s *Store) Close() { s.pool.Close() }

func digest(key string) []byte {
	h := sha256.Sum256([]byte(key))
	return h[:]
}

// Allow shares a fixed one-minute window across Vercel instances.
func (s *Store) Allow(ctx context.Context, bucket string, maxHits int) (bool, error) {
	const query string = `
		INSERT INTO family.limits (bucket, until_at, hits)
		VALUES ($1, now() + interval '1 minute',1)
		ON CONFLICT (bucket) DO UPDATE SET
		hits = CASE WHEN limits.until_at <= now() THEN 1 ELSE limits.hits + 1 END,
		until_at = CASE WHEN limits.until_at <= now() THEN excluded.until_at ELSE limits.until_at END
		WHERE limits.until_at <= now() OR limits.hits < $2
		RETURNING hits
	`
	var hits int
	err := s.pool.QueryRow(ctx, query, bucket, maxHits).Scan(&hits)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("check request limit: %w", err)
	}
	return true, nil
}
