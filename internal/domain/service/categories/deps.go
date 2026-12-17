package categories

import (
	"context"

	"github.com/batrusha262-debug/tg_calc/internal/domain/entity"
)

type Source interface {
	CreateCategory(context.Context, entity.Category) (bool, error)
	ListCategories(context.Context) ([]entity.Category, error)
}

type Service struct {
	Source Source
}
