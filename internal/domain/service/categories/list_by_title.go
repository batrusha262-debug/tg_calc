package categories

import (
	"cmp"
	"context"
	"fmt"
	"slices"

	"github.com/batrusha262-debug/tg_calc/internal/domain/entity"
)

func (s Service) ListByTitle(ctx context.Context) ([]entity.Category, error) {
	items, err := s.Source.ListCategories(ctx)
	if err != nil {
		return nil, fmt.Errorf("list budget categories: %w", err)
	}
	slices.SortFunc(items, func(a, b entity.Category) int {
		if a.Income() != b.Income() {
			if a.Income() {
				return 1
			}
			return -1
		}
		return cmp.Or(cmp.Compare(titleKey(a.Title), titleKey(b.Title)), cmp.Compare(a.Code, b.Code))
	})
	return items, nil
}
