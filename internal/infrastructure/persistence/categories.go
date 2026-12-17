package persistence

import (
	"context"
	"fmt"

	"github.com/batrusha262-debug/tg_calc/internal/domain/entity"
	"github.com/jackc/pgx/v5"
)

func (s *Store) CreateCategory(ctx context.Context, category entity.Category) (bool, error) {
	const query string = `
		INSERT INTO family.categories (code, title, icon)
		VALUES ($1, $2, $3)
		ON CONFLICT DO NOTHING
	`
	tag, err := s.pool.Exec(ctx, query, category.Code, category.Title, category.Icon)
	if err != nil {
		return false, fmt.Errorf("insert category: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

func (s *Store) ListCategories(ctx context.Context) ([]entity.Category, error) {
	const query string = `
		SELECT code, title, icon FROM family.categories
	`
	rows, err := s.pool.Query(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("query categories: %w", err)
	}
	items, err := pgx.CollectRows(rows, pgx.RowToStructByPos[entity.Category])
	if err != nil {
		return nil, fmt.Errorf("scan categories: %w", err)
	}
	return items, nil
}
